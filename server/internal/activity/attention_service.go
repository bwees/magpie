package activity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrAttentionNotFound = apperr.New(apperr.KindNotFound, "attention_not_found", "no such attention item")
	// ErrNotDismissible is returned for a request or an issue: they stay until someone decides.
	ErrNotDismissible = apperr.New(apperr.KindConflict, "attention_not_dismissible", "requests and issues stay until someone decides")
	// ErrNotMutable is returned for an item without a title, or a request or an issue.
	ErrNotMutable = apperr.New(apperr.KindConflict, "attention_not_mutable", "only a title's problems can be muted")
)

type SnoozeLength string

const (
	SnoozeDay  SnoozeLength = "DAY"
	SnoozeWeek SnoozeLength = "WEEK"
)

func (SnoozeLength) Values() []SnoozeLength { return []SnoozeLength{SnoozeDay, SnoozeWeek} }

const (
	day  = 24 * time.Hour
	week = 7 * day
)

var snoozeLengths = map[SnoozeLength]time.Duration{SnoozeDay: day, SnoozeWeek: week}

// watchFor is how long Magpie retries a cause on its own before the item needs the user. Causes not in
// the map need the user at once.
var watchFor = map[string]time.Duration{
	api.CauseAgentOffline: 10 * time.Minute,
	api.CauseServiceDown:  10 * time.Minute,
	api.CauseNoRelease:    14 * day,
}

func tierOf(cause string, opened, now time.Time) string {
	if wait, ok := watchFor[cause]; ok && now.Sub(opened) < wait {
		return api.TierWatching
	}
	return api.TierNeedsYou
}

const episodeCodeFormat = "S%02dE%02d"

func (s *Service) episodeScope(ctx context.Context, episodes []domain.EpisodeID) (string, error) {
	switch len(episodes) {
	case 0:
		return "", nil
	case 1:
		episode, err := s.catalog.Episode(ctx, episodes[0])
		if errors.Is(err, catalogapi.ErrNotFound) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(episodeCodeFormat, episode.Season, episode.Number), nil
	}
	return plural(len(episodes), "episode", "episodes"), nil
}

// agentName is the agent's host name, or "" when Transcode doesn't know it.
func (s *Service) agentName(ctx context.Context, agent domain.AgentID) (string, error) {
	if agent == "" {
		return "", nil
	}
	agents, err := s.transcode.Agents(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range agents {
		if a.ID == agent {
			return a.Hostname, nil
		}
	}
	return "", nil
}

type attentionID string

// applyAttention opens or clears one item and publishes AttentionChanged. An item that is open already takes the
// newest text and scope. A clear also marks the dismissed items of that problem cleared and resolves its notices.
func (s *Service) applyAttention(ctx context.Context, ev event, change attentionChange) error {
	open, err := s.repo.openAttention(ctx, change.Kind, change.Ref)
	switch {
	case err != nil:
		return err
	case !change.Open:
		return s.clearAttention(ctx, ev, change, open)
	case open != nil:
		return s.refreshAttention(ctx, change, open)
	}
	item := &attentionRow{
		ID: string(domain.NewID[attentionID]()), Kind: change.Kind, Ref: change.Ref, OpenedAt: ev.At, OpenedEventID: ev.ID,
	}
	if err := s.describeAttention(ctx, change, item); err != nil {
		return err
	}
	if err := s.repo.addAttention(ctx, item); err != nil {
		return err
	}
	return s.attentionChanged(ctx, item, true)
}

func (s *Service) clearAttention(ctx context.Context, ev event, change attentionChange, open *attentionRow) error {
	dismissed, err := s.repo.clearDismissed(ctx, change.Kind, change.Ref, ev.At)
	if err != nil {
		return err
	}
	if open == nil && dismissed == 0 {
		return nil
	}
	item := &attentionRow{Kind: change.Kind, Ref: change.Ref}
	if open != nil {
		item = open
		item.ClearedAt, item.ClearedEventID = &ev.At, &ev.ID
		if err := s.repo.saveAttention(ctx, item); err != nil {
			return err
		}
	}
	if err := s.repo.resolveNotifications(ctx, change.Kind, change.Ref, ev.At); err != nil {
		return err
	}
	return s.attentionChanged(ctx, item, false)
}

// refreshAttention updates an open item's text and scope, e.g. when another episode of a title fails.
func (s *Service) refreshAttention(ctx context.Context, change attentionChange, open *attentionRow) error {
	before := *open
	if err := s.describeAttention(ctx, change, open); err != nil {
		return err
	}
	if before.Text == open.Text && before.Scope == open.Scope && before.Cause == open.Cause {
		return nil
	}
	if err := s.repo.saveAttention(ctx, open); err != nil {
		return err
	}
	return s.attentionChanged(ctx, open, true)
}

func (s *Service) attentionChanged(ctx context.Context, item *attentionRow, open bool) error {
	count, err := s.repo.openAttentionCount(ctx)
	if err != nil {
		return err
	}
	return s.events.Publish(ctx, api.AttentionChanged{
		Item: item.ID, Kind: item.Kind, Ref: item.Ref, Open: open, Count: count,
	})
}

func (s *Service) describeAttention(ctx context.Context, change attentionChange, item *attentionRow) error {
	item.Text, item.Cause, item.Action, item.Subject = change.Text, change.Cause, causeActions[change.Cause], change.Subject
	if change.Job != nil {
		job := string(*change.Job)
		item.JobID = &job
	}
	title, episodes := change.Title, change.Episodes
	for _, ref := range []struct {
		kind refKind
		id   string
	}{{refMediaFile, string(change.File)}, {refDownload, string(change.Download)}} {
		if title != nil || ref.id == "" {
			continue
		}
		found, refEpisodes, ok, err := s.repo.lookup(ctx, ref.kind, ref.id)
		if err != nil {
			return err
		}
		if ok {
			title, episodes = &found, refEpisodes
		}
	}
	if title != nil {
		id := string(*title)
		item.TitleID = &id
	}
	scope, err := s.episodeScope(ctx, episodes)
	if err != nil {
		return err
	}
	item.Scope = scope
	if change.Agent != "" {
		name, err := s.agentName(ctx, change.Agent)
		if err != nil {
			return err
		}
		item.Subject = name
	}
	return nil
}

// Attention returns the open items a user sees: snoozed items and muted titles' problems stay hidden.
// Each item gets its tier.
func (s *Service) Attention(ctx context.Context) ([]api.AttentionItem, error) {
	items, err := s.repo.Attention(ctx)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	visible := slices.DeleteFunc(items, func(item api.AttentionItem) bool {
		snoozed := item.SnoozedUntil != nil && item.SnoozedUntil.After(now)
		return snoozed || (item.Muted && item.Mutable())
	})
	for i := range visible {
		visible[i].Tier = tierOf(visible[i].Cause, visible[i].OpenedAt, now)
	}
	return visible, nil
}

// ResolvedAttention returns the items that cleared on their own since the given time, newest first.
func (s *Service) ResolvedAttention(ctx context.Context, since time.Time) ([]api.AttentionItem, error) {
	return s.repo.resolvedAttention(ctx, since)
}

// SnoozeAttention hides an item for one of the snooze lengths.
func (s *Service) SnoozeAttention(ctx context.Context, id string, length SnoozeLength) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *attentionRow) (bool, error) {
		until := s.clock.Now().UTC().Add(snoozeLengths[length])
		row.SnoozedUntil = &until
		return false, s.repo.saveAttention(ctx, row)
	})
}

// DismissAttention clears one problem without a clearing event. A later event can open it again.
func (s *Service) DismissAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *attentionRow) (bool, error) {
		if !row.item(false).Dismissible() {
			return false, ErrNotDismissible
		}
		if row.ClearedAt != nil {
			return false, nil
		}
		now := s.clock.Now().UTC()
		row.ClearedAt, row.DismissedAt = &now, &now
		return false, s.repo.saveAttention(ctx, row)
	})
}

// MuteAttention hides every problem of the item's title until the user restores it.
func (s *Service) MuteAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *attentionRow) (bool, error) {
		if !row.item(false).Mutable() {
			return false, ErrNotMutable
		}
		return false, s.repo.mute(ctx, *row.TitleID, s.clock.Now())
	})
}

// RestoreAttention undoes a snooze, a dismissal or a mute of the item's title. A dismissed item comes back
// only while its problem has not cleared and no newer item of the same kind and ref is open.
func (s *Service) RestoreAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *attentionRow) (bool, error) {
		if row.TitleID != nil {
			if err := s.repo.unmute(ctx, *row.TitleID); err != nil {
				return false, err
			}
		}
		row.SnoozedUntil = nil
		if row.DismissedAt != nil && row.ProblemClearedAt == nil {
			open, err := s.repo.openAttention(ctx, row.Kind, row.Ref)
			if err != nil {
				return false, err
			}
			if open == nil {
				row.ClearedAt, row.DismissedAt = nil, nil
			}
		}
		return true, s.repo.saveAttention(ctx, row)
	})
}

// changeAttention runs one user change on an item and tells live views. open says whether the change
// shows the item again.
func (s *Service) changeAttention(ctx context.Context, id string, change func(context.Context, *attentionRow) (bool, error)) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.repo.attentionItem(ctx, id)
		if err != nil {
			return err
		}
		open, err := change(ctx, &row)
		if err != nil {
			return err
		}
		return s.attentionChanged(ctx, &row, open)
	})
}
