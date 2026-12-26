package services

import (
	"context"
	"errors"
	"net/url"
	"slices"

	"magpie/internal/clients"
	"magpie/internal/config"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// ErrTitleHidden is returned when a requester asks about a title they didn't request.
var ErrTitleHidden = apperr.New(apperr.KindNotFound, "", "no activity for this title")

type ActivityService struct {
	*Base
	live   *providers.LiveProgress
	sender clients.NotificationSender
	// baseURL makes external notification links absolute. Without a host, the messages have no link.
	baseURL url.URL
}

func NewActivityService(base *Base, live *providers.LiveProgress, sender clients.NotificationSender, c config.Config) *ActivityService {
	return &ActivityService{Base: base, live: live, sender: sender, baseURL: c.BaseURL}
}

// recordEntry writes the event to the timeline of its title and to the global history.
func (s *ActivityService) recordEntry(ctx context.Context, ev event) error {
	d, err := s.described(ctx, ev.Message)
	if err != nil {
		return err
	}
	entry := domain.TimelineEntry{
		EventID: ev.ID, Type: ev.Type(), Severity: d.Severity, Title: d.Title, Episodes: d.Episodes, Topic: d.Topic, TopicName: d.TopicName,
		Text: d.Text, Detail: d.Detail, At: ev.At,
	}
	if entry.Title != nil {
		if err := s.recordTimeline(ctx, ev, *entry.Title, entry); err != nil {
			return err
		}
	}
	return s.recordHistory(ctx, ev, entry)
}

// recordTimeline adds the entry to the title's timeline. TitleRemoved deletes the timeline instead.
func (s *ActivityService) recordTimeline(ctx context.Context, ev event, title domain.TitleID, entry domain.TimelineEntry) error {
	if _, ok := ev.Message.(events.TitleRemoved); ok {
		if err := s.activity.MarkRemoved(ctx, title, ev.At); err != nil {
			return err
		}
		if err := s.activity.DeleteTimeline(ctx, title); err != nil {
			return err
		}
		return s.announce(ctx, events.ProjectionTimeline, &title)
	}
	if removed, err := s.activity.Removed(ctx, title); err != nil || removed {
		return err
	}
	if err := s.activity.AddTimeline(ctx, title, entry); err != nil {
		return err
	}
	return s.announce(ctx, events.ProjectionTimeline, &title)
}

// recordHistory adds the entry to the global history, with the title's name as it is now.
func (s *ActivityService) recordHistory(ctx context.Context, ev event, entry domain.TimelineEntry) error {
	if err := s.historyNames(ctx, ev.Message, &entry); err != nil {
		return err
	}
	if entry.Title != nil {
		title, err := s.catalog.Title(ctx, *entry.Title)
		if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return err
		}
		entry.TitleName = title.Name
	}
	if err := s.activity.AddHistory(ctx, entry); err != nil {
		return err
	}
	return s.announce(ctx, events.ProjectionHistory, nil)
}

// updatePipeline applies the event's facet changes to the rows it targets and recomputes their stage.
func (s *ActivityService) updatePipeline(ctx context.Context, ev event) error {
	switch e := ev.Message.(type) {
	case events.TitleRemoved:
		return s.removePipeline(ctx, ev, e.Title)
	case events.EpisodeGroupChanged:
		return s.renumber(ctx, e)
	}
	changesOf, ok := pipelineChanges[ev.Type()]
	if !ok {
		return nil
	}
	var touched []domain.TitleID
	for _, change := range changesOf(ev.Message) {
		rows, err := s.targetRows(ctx, change)
		if err != nil {
			return err
		}
		for i := range rows {
			if err := applyChange(&rows[i], change, ev); err != nil {
				return err
			}
			if err := s.activity.SavePipelineRow(ctx, &rows[i]); err != nil {
				return err
			}
			if title := domain.TitleID(rows[i].TitleID); !slices.Contains(touched, title) {
				touched = append(touched, title)
			}
		}
	}
	for _, title := range touched {
		if err := s.pipelineChanged(ctx, ev, title); err != nil {
			return err
		}
	}
	return nil
}

// pipelineChanged opens or clears the title's PIPELINE_FAILED item and announces its pipeline.
func (s *ActivityService) pipelineChanged(ctx context.Context, ev event, title domain.TitleID) error {
	failed, err := s.activity.TitleFailures(ctx, title)
	if err != nil {
		return err
	}
	if err := s.applyAttention(ctx, ev, pipelineAttention(title, failed)); err != nil {
		return err
	}
	return s.announce(ctx, events.ProjectionPipeline, &title)
}

// updateAttention opens and clears attention items. PIPELINE_FAILED items follow the pipeline instead.
func (s *ActivityService) updateAttention(ctx context.Context, ev event) error {
	changesOf, ok := attentionChanges[ev.Type()]
	if !ok {
		return nil
	}
	for _, change := range changesOf(ev.Message) {
		if err := s.applyAttention(ctx, ev, change); err != nil {
			return err
		}
	}
	return nil
}

// PruneHistory deletes history older than the retention setting.
func (s *ActivityService) PruneHistory(ctx context.Context) error {
	days, err := historyRetentionDays.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	return s.activity.PruneHistory(ctx, s.clock.Now().AddDate(0, 0, -days))
}

// described renders m and fills in its title and episodes from what earlier events said about its
// file, download or search.
func (s *ActivityService) described(ctx context.Context, m domain.Message) (description, error) {
	d := Describe(m)
	if d.Title != nil && len(d.Episodes) > 0 {
		return d, nil
	}
	for _, ref := range []struct {
		kind domain.RefKind
		id   string
	}{
		{repositories.RefMediaFile, ptrValue(d.MediaFile)},
		{repositories.RefDownload, ptrValue(d.Download)},
		{repositories.RefSearch, ptrValue(d.Search)},
	} {
		if ref.id == "" {
			continue
		}
		title, episodes, found, err := s.activity.Lookup(ctx, ref.kind, ref.id)
		if err != nil {
			return d, err
		}
		if !found || (d.Title != nil && *d.Title != title) {
			continue
		}
		d.Title, d.Episodes = &title, episodes
		return d, nil
	}
	return d, nil
}

func ptrValue[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// rememberRefs records which title and episodes a new search, download or file belongs to, for the later
// events that carry only its ID.
func (s *ActivityService) rememberRefs(ctx context.Context, m domain.Message) error {
	switch e := m.(type) {
	case events.SearchStarted:
		return s.activity.Remember(ctx, repositories.RefSearch, string(e.Search), e.Title, e.Episodes)
	case events.ReleaseGrabbed:
		return s.activity.Remember(ctx, repositories.RefDownload, string(e.Download), e.Title, e.Episodes)
	case events.DownloadCompleted:
		return s.activity.Remember(ctx, repositories.RefDownload, string(e.Download), e.Title, e.Episodes)
	case events.FileImported:
		return s.activity.Remember(ctx, repositories.RefMediaFile, string(e.MediaFile), e.Title, subtitleEpisodeIDs(e.Episodes))
	}
	return nil
}

func (s *ActivityService) removePipeline(ctx context.Context, ev event, title domain.TitleID) error {
	if err := s.activity.DeletePipeline(ctx, title); err != nil {
		return err
	}
	return s.pipelineChanged(ctx, ev, title)
}

func (s *ActivityService) renumber(ctx context.Context, changed events.EpisodeGroupChanged) error {
	for _, move := range changed.Moves {
		if err := s.activity.Renumber(ctx, changed.Title, move); err != nil {
			return err
		}
	}
	return s.announce(ctx, events.ProjectionPipeline, &changed.Title)
}

// targetRows loads the rows a change selects, creating missing ones when the change creates rows.
func (s *ActivityService) targetRows(ctx context.Context, change pipelineChange) ([]models.PipelineRow, error) {
	target := change.Target
	if target.File != "" {
		return s.activity.PipelineRowsOfFile(ctx, target.File)
	}
	if target.Downloading != "" {
		return s.activity.PipelineRowsDownloading(ctx, target.Downloading)
	}
	for _, ref := range []struct {
		kind domain.RefKind
		id   string
	}{{repositories.RefDownload, string(target.Download)}, {repositories.RefSearch, string(target.Search)}} {
		if ref.id == "" {
			continue
		}
		title, episodes, found, err := s.activity.Lookup(ctx, ref.kind, ref.id)
		if err != nil {
			return nil, err
		}
		if found {
			target.Title, target.Episodes = title, episodes
		}
	}
	if target.Title == "" {
		return nil, nil
	}
	if removed, err := s.activity.Removed(ctx, target.Title); err != nil || removed {
		return nil, err
	}

	keys := episodeKeys(target)
	rows, err := s.activity.PipelineRows(ctx, target.Title, keys)
	if err != nil || !change.Create {
		return rows, err
	}
	missing := slices.DeleteFunc(slices.Clone(keys), func(key string) bool {
		return slices.ContainsFunc(rows, func(r models.PipelineRow) bool { return r.EpisodeID == key })
	})
	if len(missing) == 0 {
		return rows, nil
	}
	numbering, err := s.numbering(ctx, target.Title, missing)
	if err != nil {
		return nil, err
	}
	for _, key := range missing {
		n := numbering[key]
		rows = append(rows, models.PipelineRow{TitleID: string(target.Title), EpisodeID: key, Season: n.season, Number: n.number, File: domain.FileNone})
	}
	return rows, nil
}

// episodeKeys are the episode_id values a target selects; nil selects every row of the title.
func episodeKeys(target rowTarget) []string {
	if target.Movie {
		return []string{domain.MovieEpisode}
	}
	if len(target.Episodes) == 0 {
		return nil
	}
	keys := make([]string, 0, len(target.Episodes))
	for _, episode := range target.Episodes {
		keys = append(keys, string(episode))
	}
	return keys
}

type episodeNumber struct{ season, number int }

// numbering finds where new episode rows sort. Episodes the catalog doesn't know sort first.
func (s *ActivityService) numbering(ctx context.Context, title domain.TitleID, keys []string) (map[string]episodeNumber, error) {
	numbers := map[string]episodeNumber{}
	if slices.Equal(keys, []string{domain.MovieEpisode}) {
		return numbers, nil
	}
	episodes, err := s.catalog.Episodes(ctx, title)
	if errors.Is(err, apperr.ErrNotFound) {
		return numbers, nil
	}
	if err != nil {
		return nil, err
	}
	for _, episode := range episodes {
		numbers[string(episode.ID)] = episodeNumber{season: episode.Season, number: episode.Number}
	}
	return numbers, nil
}

func applyChange(row *models.PipelineRow, change pipelineChange, ev event) error {
	f, err := row.Facets()
	if err != nil {
		return err
	}
	f.At = ev.At
	change.Apply(&f)
	row.LastEventID, row.UpdatedAt = ev.ID, ev.At
	return row.SetFacets(f)
}

// announce tells live views that a projection changed.
func (s *ActivityService) announce(ctx context.Context, projection string, title *domain.TitleID) error {
	return s.events.Publish(ctx, events.ProjectionUpdated{Projection: projection, Title: title})
}

// mayView reports whether viewer may see a title's activity: admins see all, requesters the titles they
// requested, or every requested title with ViewOthersRequests.
func (s *ActivityService) mayView(ctx context.Context, viewer domain.Principal, title domain.TitleID) (bool, error) {
	if viewer.Admin {
		return true, nil
	}
	requesters, err := s.requests.Requesters(ctx, title)
	if err != nil {
		return false, err
	}
	return slices.Contains(requesters, viewer.User) || (viewer.Permissions.ViewOthersRequests && len(requesters) > 0), nil
}

// Timeline returns a title's timeline. Requesters see only milestones, without details such as release names.
func (s *ActivityService) Timeline(ctx context.Context, viewer domain.Principal, title domain.TitleID, p domain.Page) ([]domain.TimelineEntry, error) {
	allowed, err := s.mayView(ctx, viewer, title)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrTitleHidden
	}
	entries, err := s.activity.TimelineRow(ctx, title, !viewer.Admin, p)
	if err != nil || viewer.Admin {
		return entries, err
	}
	for i := range entries {
		entries[i].Detail = ""
	}
	return entries, nil
}

func (s *ActivityService) visible(ctx context.Context, viewer domain.Principal, titles []domain.TitleID) ([]domain.TitleID, error) {
	visible := make([]domain.TitleID, 0, len(titles))
	for _, title := range titles {
		allowed, err := s.mayView(ctx, viewer, title)
		if err != nil {
			return nil, err
		}
		if allowed {
			visible = append(visible, title)
		}
	}
	return visible, nil
}

func (s *ActivityService) History(ctx context.Context, f events.HistoryFilter, p domain.Page) ([]domain.TimelineEntry, error) {
	return s.activity.History(ctx, f, p)
}
