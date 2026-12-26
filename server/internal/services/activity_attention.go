package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// attentionChange opens or clears the item of (Kind, Ref). File and Download find the title of an item
// keyed by a file or a download. Episodes set the item's scope when Scope is empty.
type attentionChange struct {
	Kind     string
	Ref      string
	Open     bool
	Title    *domain.TitleID
	File     domain.MediaFileID
	Download domain.DownloadID
	Episodes []domain.EpisodeID
	Agent    domain.AgentID
	Job      *domain.JobID
	Cause    string
	Scope    string
	Subject  string
	Text     string
	Action   string
}

var attentionChanges = map[string]func(domain.Message) []attentionChange{}

// onAttention registers which attention items events of one type open or clear.
func onAttention[T domain.Message](fn func(T) []attentionChange) {
	var zero T
	attentionChanges[zero.Type()] = func(m domain.Message) []attentionChange { return fn(m.(T)) }
}

func clearItem(kind, ref string) []attentionChange {
	return []attentionChange{{Kind: kind, Ref: ref}}
}

// issueCauses maps an issue's kind to its cause. An unknown kind is ISSUE_OTHER.
var issueCauses = map[string]string{
	domain.IssueKindVideo:    domain.CauseIssueVideo,
	domain.IssueKindAudio:    domain.CauseIssueAudio,
	domain.IssueKindSubtitle: domain.CauseIssueSubtitle,
	domain.IssueKindOther:    domain.CauseIssueOther,
}

// causeActions is the one action that fixes each cause.
var causeActions = map[string]string{
	domain.CauseRequest:          domain.ActionApprove,
	domain.CauseIssueVideo:       domain.ActionRegrab,
	domain.CauseIssueAudio:       domain.ActionRegrab,
	domain.CauseIssueSubtitle:    domain.ActionRerunSubtitles,
	domain.CauseIssueOther:       domain.ActionOpenIssue,
	domain.CauseNoRelease:        domain.ActionSearchAgain,
	domain.CausePipelineFailed:   domain.ActionOpenTitle,
	domain.CauseImportFailed:     domain.ActionRetryImport,
	domain.CauseImportNeedsFiles: domain.ActionMapFiles,
	domain.CauseTranscodeFailed:  domain.ActionRetry,
	domain.CauseGPUJobFailed:     domain.ActionRetry,
	domain.CauseAgentOffline:     domain.ActionViewAgent,
	domain.CauseServiceDown:      domain.ActionOpenSettings,
}

func issueCause(kind string) string {
	if cause, ok := issueCauses[kind]; ok {
		return cause
	}
	return domain.CauseIssueOther
}

func init() {
	onAttention(func(e events.RequestCreated) []attentionChange {
		return []attentionChange{{
			Kind: domain.AttentionRequestPending, Ref: string(e.Request), Open: true, Cause: domain.CauseRequest,
			Text: capitalize(humanize(e.Kind)) + " request waiting for approval",
		}}
	})
	onAttention(func(e events.RequestApproved) []attentionChange {
		return clearItem(domain.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e events.RequestDeclined) []attentionChange {
		return clearItem(domain.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e events.RequestCancelled) []attentionChange {
		return clearItem(domain.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e events.IssueReported) []attentionChange {
		change := attentionChange{
			Kind: domain.AttentionIssueOpen, Ref: string(e.Issue), Open: true, Title: &e.Title, Cause: issueCause(e.Kind),
			Text: capitalize(humanize(e.Kind) + " issue reported"),
		}
		if e.Episode != nil {
			change.Episodes = []domain.EpisodeID{*e.Episode}
		}
		return []attentionChange{change}
	})
	onAttention(func(e events.IssueResolved) []attentionChange {
		return clearItem(domain.AttentionIssueOpen, string(e.Issue))
	})

	onAttention(func(e events.ImportFailed) []attentionChange {
		change := attentionChange{
			Kind: domain.AttentionImportStopped, Ref: string(e.Download), Open: true, Download: e.Download,
			Cause: domain.CauseImportFailed, Text: "Import failed: " + e.Reason,
		}
		if e.Manual {
			change.Cause, change.Text = domain.CauseImportNeedsFiles, "Import stopped: "+e.Reason
		}
		return []attentionChange{change}
	})
	onAttention(func(e events.ImportRemoved) []attentionChange {
		return clearItem(domain.AttentionImportStopped, string(e.Download))
	})
	onAttention(func(e events.FileImported) []attentionChange {
		if e.Download == nil {
			return nil
		}
		return clearItem(domain.AttentionImportStopped, string(*e.Download))
	})

	onAttention(func(e events.JobFailed) []attentionChange {
		if !e.Final {
			return nil
		}
		job := e.Job
		if e.Kind == domain.JobKindTranscode {
			return []attentionChange{{
				Kind: domain.AttentionTranscodeFailed, Ref: string(e.MediaFile), Open: true, File: e.MediaFile, Job: &job,
				Cause: domain.CauseTranscodeFailed, Text: "Transcode failed: " + e.Reason,
			}}
		}
		return []attentionChange{{
			Kind: domain.AttentionGPUJobFailed, Ref: string(e.MediaFile), Open: true, File: e.MediaFile, Job: &job,
			Cause: domain.CauseGPUJobFailed, Text: jobKindText[e.Kind] + " failed: " + e.Reason,
		}}
	})
	onAttention(func(e events.JobQueued) []attentionChange {
		if e.Kind == domain.JobKindTranscode {
			return clearItem(domain.AttentionTranscodeFailed, string(e.MediaFile))
		}
		return clearItem(domain.AttentionGPUJobFailed, string(e.MediaFile))
	})
	onAttention(func(e events.FileTranscoded) []attentionChange {
		return clearItem(domain.AttentionTranscodeFailed, string(e.MediaFile))
	})
	onAttention(func(e events.AgentOffline) []attentionChange {
		return []attentionChange{{
			Kind: domain.AttentionAgentOffline, Ref: string(e.Agent), Open: true, Agent: e.Agent, Cause: domain.CauseAgentOffline,
			Text: "Offline. Its jobs wait for another agent.",
		}}
	})
	onAttention(func(e events.AgentOnline) []attentionChange {
		return clearItem(domain.AttentionAgentOffline, string(e.Agent))
	})

	onAttention(func(e events.ServiceHealthChanged) []attentionChange {
		if e.Healthy {
			return clearItem(domain.AttentionServiceDown, string(e.Service))
		}
		return []attentionChange{{
			Kind: domain.AttentionServiceDown, Ref: string(e.Service), Open: true, Cause: domain.CauseServiceDown,
			Subject: serviceName(e.Service), Text: serviceName(e.Service) + " unreachable",
		}}
	})
}

// pipelineAttention is the PIPELINE_FAILED change for a title, given its failed rows in season/number order.
// The item names the first failure and counts the failed episodes.
func pipelineAttention(title domain.TitleID, failed []models.PipelineRow) attentionChange {
	change := attentionChange{Kind: domain.AttentionPipelineFailed, Ref: string(title), Title: &title}
	if len(failed) == 0 {
		return change
	}
	change.Open, change.Text, change.Cause = true, failed[0].Detail, domain.CausePipelineFailed
	if failed[0].Stage == domain.StageSearching {
		change.Cause = domain.CauseNoRelease
	}
	for _, row := range failed {
		if row.EpisodeID != domain.MovieEpisode {
			change.Episodes = append(change.Episodes, domain.EpisodeID(row.EpisodeID))
		}
	}
	return change
}

const (
	Day  = 24 * time.Hour
	week = 7 * Day
)

var snoozeLengths = map[domain.SnoozeLength]time.Duration{domain.SnoozeDay: Day, domain.SnoozeWeek: week}

// WatchFor is how long Magpie retries a cause on its own before the item needs the user. Causes not in
// the map need the user at once.
var WatchFor = map[string]time.Duration{
	domain.CauseAgentOffline: 10 * time.Minute,
	domain.CauseServiceDown:  10 * time.Minute,
	domain.CauseNoRelease:    14 * Day,
}

func tierOf(cause string, opened, now time.Time) string {
	if wait, ok := WatchFor[cause]; ok && now.Sub(opened) < wait {
		return domain.TierWatching
	}
	return domain.TierNeedsYou
}

const episodeCodeFormat = "S%02dE%02d"

func (s *ActivityService) episodeScope(ctx context.Context, episodes []domain.EpisodeID) (string, error) {
	switch len(episodes) {
	case 0:
		return "", nil
	case 1:
		episode, err := s.catalog.Episode(ctx, episodes[0])
		if errors.Is(err, apperr.ErrNotFound) {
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
func (s *ActivityService) agentName(ctx context.Context, agent domain.AgentID) (string, error) {
	if agent == "" {
		return "", nil
	}
	agents, err := s.transcodes.Agents(ctx)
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
func (s *ActivityService) applyAttention(ctx context.Context, ev event, change attentionChange) error {
	open, err := s.activity.OpenAttention(ctx, change.Kind, change.Ref)
	switch {
	case err != nil:
		return err
	case !change.Open:
		return s.clearAttention(ctx, ev, change, open)
	case open != nil:
		return s.refreshAttention(ctx, change, open)
	}
	item := &models.AttentionRow{
		ID: string(domain.NewID[attentionID]()), Kind: change.Kind, Ref: change.Ref, OpenedAt: ev.At, OpenedEventID: ev.ID,
	}
	if err := s.describeAttention(ctx, change, item); err != nil {
		return err
	}
	if err := s.activity.AddAttention(ctx, item); err != nil {
		return err
	}
	return s.attentionChanged(ctx, item, true)
}

func (s *ActivityService) clearAttention(ctx context.Context, ev event, change attentionChange, open *models.AttentionRow) error {
	dismissed, err := s.activity.ClearDismissed(ctx, change.Kind, change.Ref, ev.At)
	if err != nil {
		return err
	}
	if open == nil && dismissed == 0 {
		return nil
	}
	item := &models.AttentionRow{Kind: change.Kind, Ref: change.Ref}
	if open != nil {
		item = open
		item.ClearedAt, item.ClearedEventID = &ev.At, &ev.ID
		if err := s.activity.SaveAttention(ctx, item); err != nil {
			return err
		}
	}
	if err := s.activity.ResolveNotifications(ctx, change.Kind, change.Ref, ev.At); err != nil {
		return err
	}
	return s.attentionChanged(ctx, item, false)
}

// refreshAttention updates an open item's text and scope, e.g. when another episode of a title fails.
func (s *ActivityService) refreshAttention(ctx context.Context, change attentionChange, open *models.AttentionRow) error {
	before := *open
	if err := s.describeAttention(ctx, change, open); err != nil {
		return err
	}
	if before.Text == open.Text && before.Scope == open.Scope && before.Cause == open.Cause {
		return nil
	}
	if err := s.activity.SaveAttention(ctx, open); err != nil {
		return err
	}
	return s.attentionChanged(ctx, open, true)
}

func (s *ActivityService) attentionChanged(ctx context.Context, item *models.AttentionRow, open bool) error {
	count, err := s.activity.OpenAttentionCount(ctx)
	if err != nil {
		return err
	}
	return s.events.Publish(ctx, events.AttentionChanged{
		Item: item.ID, Kind: item.Kind, Ref: item.Ref, Open: open, Count: count,
	})
}

func (s *ActivityService) describeAttention(ctx context.Context, change attentionChange, item *models.AttentionRow) error {
	item.Text, item.Cause, item.Action, item.Subject = change.Text, change.Cause, causeActions[change.Cause], change.Subject
	if change.Job != nil {
		job := string(*change.Job)
		item.JobID = &job
	}
	title, episodes := change.Title, change.Episodes
	for _, ref := range []struct {
		kind domain.RefKind
		id   string
	}{{repositories.RefMediaFile, string(change.File)}, {repositories.RefDownload, string(change.Download)}} {
		if title != nil || ref.id == "" {
			continue
		}
		found, refEpisodes, ok, err := s.activity.Lookup(ctx, ref.kind, ref.id)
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
func (s *ActivityService) Attention(ctx context.Context) ([]domain.AttentionItem, error) {
	items, err := s.activity.Attention(ctx)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	visible := slices.DeleteFunc(items, func(item domain.AttentionItem) bool {
		snoozed := item.SnoozedUntil != nil && item.SnoozedUntil.After(now)
		return snoozed || (item.Muted && item.Mutable())
	})
	for i := range visible {
		visible[i].Tier = tierOf(visible[i].Cause, visible[i].OpenedAt, now)
	}
	return visible, nil
}

// ResolvedAttention returns the items that cleared on their own since the given time, newest first.
func (s *ActivityService) ResolvedAttention(ctx context.Context, since time.Time) ([]domain.AttentionItem, error) {
	return s.activity.ResolvedAttention(ctx, since)
}

// SnoozeAttention hides an item for one of the snooze lengths.
func (s *ActivityService) SnoozeAttention(ctx context.Context, id string, length domain.SnoozeLength) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *models.AttentionRow) (bool, error) {
		until := s.clock.Now().UTC().Add(snoozeLengths[length])
		row.SnoozedUntil = &until
		return false, s.activity.SaveAttention(ctx, row)
	})
}

// DismissAttention clears one problem without a clearing event. A later event can open it again.
func (s *ActivityService) DismissAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *models.AttentionRow) (bool, error) {
		if !row.Item(false).Dismissible() {
			return false, domain.ErrNotDismissible
		}
		if row.ClearedAt != nil {
			return false, nil
		}
		now := s.clock.Now().UTC()
		row.ClearedAt, row.DismissedAt = &now, &now
		return false, s.activity.SaveAttention(ctx, row)
	})
}

// MuteAttention hides every problem of the item's title until the user restores it.
func (s *ActivityService) MuteAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *models.AttentionRow) (bool, error) {
		if !row.Item(false).Mutable() {
			return false, domain.ErrNotMutable
		}
		return false, s.activity.Mute(ctx, *row.TitleID, s.clock.Now())
	})
}

// RestoreAttention undoes a snooze, a dismissal or a mute of the item's title. A dismissed item comes back
// only while its problem has not cleared and no newer item of the same kind and ref is open.
func (s *ActivityService) RestoreAttention(ctx context.Context, id string) error {
	return s.changeAttention(ctx, id, func(ctx context.Context, row *models.AttentionRow) (bool, error) {
		if row.TitleID != nil {
			if err := s.activity.Unmute(ctx, *row.TitleID); err != nil {
				return false, err
			}
		}
		row.SnoozedUntil = nil
		if row.DismissedAt != nil && row.ProblemClearedAt == nil {
			open, err := s.activity.OpenAttention(ctx, row.Kind, row.Ref)
			if err != nil {
				return false, err
			}
			if open == nil {
				row.ClearedAt, row.DismissedAt = nil, nil
			}
		}
		return true, s.activity.SaveAttention(ctx, row)
	})
}

// changeAttention runs one user change on an item and tells live views. open says whether the change
// shows the item again.
func (s *ActivityService) changeAttention(ctx context.Context, id string, change func(context.Context, *models.AttentionRow) (bool, error)) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.activity.AttentionItem(ctx, id)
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
