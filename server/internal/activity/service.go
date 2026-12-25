package activity

import (
	"context"
	"errors"
	"net/url"
	"slices"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	identityapi "magpie/internal/identity/api"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/config"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

// ErrTitleHidden is returned when a requester asks about a title they didn't request.
var ErrTitleHidden = apperr.New(apperr.KindNotFound, "", "no activity for this title")

type Service struct {
	repo        *Repository
	db          *db.DB
	events      *gusset.Events
	jobs        *gusset.Jobs
	clock       *gusset.Clock
	settings    *settings.Store
	live        *LiveProgress
	catalog     catalogapi.Reader
	requests    requestsapi.Reader
	identity    identityapi.Reader
	acquisition acquisitionapi.Reader
	transcode   transcodeapi.Reader
	sender      NotificationSender
	// baseURL makes external notification links absolute. Without a host, the messages have no link.
	baseURL url.URL
}

var _ api.Importer = (*Service)(nil)

func NewService(
	repo *Repository, d *db.DB, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock,
	store *settings.Store, live *LiveProgress, catalog catalogapi.Reader, requests requestsapi.Reader, identity identityapi.Reader,
	acquisition acquisitionapi.Reader, transcode transcodeapi.Reader, sender NotificationSender, c config.Config,
) *Service {
	return &Service{
		repo: repo, db: d, events: events, jobs: jobs, clock: clock, settings: store, live: live,
		catalog: catalog, requests: requests, identity: identity, acquisition: acquisition, transcode: transcode,
		sender: sender, baseURL: c.BaseURL,
	}
}

// recordEntry writes the event to the timeline of its title and to the global history.
func (s *Service) recordEntry(ctx context.Context, ev event) error {
	d, err := s.described(ctx, ev.Message)
	if err != nil {
		return err
	}
	entry := api.TimelineEntry{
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
func (s *Service) recordTimeline(ctx context.Context, ev event, title domain.TitleID, entry api.TimelineEntry) error {
	if _, ok := ev.Message.(catalogapi.TitleRemoved); ok {
		if err := s.repo.markRemoved(ctx, title, ev.At); err != nil {
			return err
		}
		if err := s.repo.deleteTimeline(ctx, title); err != nil {
			return err
		}
		return s.announce(ctx, api.ProjectionTimeline, &title)
	}
	if removed, err := s.repo.removed(ctx, title); err != nil || removed {
		return err
	}
	if err := s.repo.addTimeline(ctx, title, entry); err != nil {
		return err
	}
	return s.announce(ctx, api.ProjectionTimeline, &title)
}

// recordHistory adds the entry to the global history, with the title's name as it is now.
func (s *Service) recordHistory(ctx context.Context, ev event, entry api.TimelineEntry) error {
	if err := s.historyNames(ctx, ev.Message, &entry); err != nil {
		return err
	}
	if entry.Title != nil {
		title, err := s.catalog.Title(ctx, *entry.Title)
		if err != nil && !errors.Is(err, catalogapi.ErrNotFound) {
			return err
		}
		entry.TitleName = title.Name
	}
	if err := s.repo.addHistory(ctx, entry); err != nil {
		return err
	}
	return s.announce(ctx, api.ProjectionHistory, nil)
}

// updatePipeline applies the event's facet changes to the rows it targets and recomputes their stage.
func (s *Service) updatePipeline(ctx context.Context, ev event) error {
	switch e := ev.Message.(type) {
	case catalogapi.TitleRemoved:
		return s.removePipeline(ctx, ev, e.Title)
	case catalogapi.EpisodeGroupChanged:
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
			if err := s.repo.savePipelineRow(ctx, &rows[i]); err != nil {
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
func (s *Service) pipelineChanged(ctx context.Context, ev event, title domain.TitleID) error {
	failed, err := s.repo.titleFailures(ctx, title)
	if err != nil {
		return err
	}
	if err := s.applyAttention(ctx, ev, pipelineAttention(title, failed)); err != nil {
		return err
	}
	return s.announce(ctx, api.ProjectionPipeline, &title)
}

// updateAttention opens and clears attention items. PIPELINE_FAILED items follow the pipeline instead.
func (s *Service) updateAttention(ctx context.Context, ev event) error {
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
func (s *Service) PruneHistory(ctx context.Context) error {
	days, err := historyRetentionDays.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	return s.repo.pruneHistory(ctx, s.clock.Now().AddDate(0, 0, -days))
}

// described renders m and fills in its title and episodes from what earlier events said about its
// file, download or search.
func (s *Service) described(ctx context.Context, m domain.Message) (description, error) {
	d := describe(m)
	if d.Title != nil && len(d.Episodes) > 0 {
		return d, nil
	}
	for _, ref := range []struct {
		kind refKind
		id   string
	}{
		{refMediaFile, ptrValue(d.MediaFile)},
		{refDownload, ptrValue(d.Download)},
		{refSearch, ptrValue(d.Search)},
	} {
		if ref.id == "" {
			continue
		}
		title, episodes, found, err := s.repo.lookup(ctx, ref.kind, ref.id)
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
func (s *Service) rememberRefs(ctx context.Context, m domain.Message) error {
	switch e := m.(type) {
	case acquisitionapi.SearchStarted:
		return s.repo.remember(ctx, refSearch, string(e.Search), e.Title, e.Episodes)
	case acquisitionapi.ReleaseGrabbed:
		return s.repo.remember(ctx, refDownload, string(e.Download), e.Title, e.Episodes)
	case acquisitionapi.DownloadCompleted:
		return s.repo.remember(ctx, refDownload, string(e.Download), e.Title, e.Episodes)
	case libraryapi.FileImported:
		return s.repo.remember(ctx, refMediaFile, string(e.MediaFile), e.Title, episodeIDs(e.Episodes))
	}
	return nil
}

func (s *Service) removePipeline(ctx context.Context, ev event, title domain.TitleID) error {
	if err := s.repo.deletePipeline(ctx, title); err != nil {
		return err
	}
	return s.pipelineChanged(ctx, ev, title)
}

func (s *Service) renumber(ctx context.Context, changed catalogapi.EpisodeGroupChanged) error {
	for _, move := range changed.Moves {
		if err := s.repo.renumber(ctx, changed.Title, move); err != nil {
			return err
		}
	}
	return s.announce(ctx, api.ProjectionPipeline, &changed.Title)
}

// targetRows loads the rows a change selects, creating missing ones when the change creates rows.
func (s *Service) targetRows(ctx context.Context, change pipelineChange) ([]pipelineRow, error) {
	target := change.Target
	if target.File != "" {
		return s.repo.pipelineRowsOfFile(ctx, target.File)
	}
	if target.Downloading != "" {
		return s.repo.pipelineRowsDownloading(ctx, target.Downloading)
	}
	for _, ref := range []struct {
		kind refKind
		id   string
	}{{refDownload, string(target.Download)}, {refSearch, string(target.Search)}} {
		if ref.id == "" {
			continue
		}
		title, episodes, found, err := s.repo.lookup(ctx, ref.kind, ref.id)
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
	if removed, err := s.repo.removed(ctx, target.Title); err != nil || removed {
		return nil, err
	}

	keys := episodeKeys(target)
	rows, err := s.repo.pipelineRows(ctx, target.Title, keys)
	if err != nil || !change.Create {
		return rows, err
	}
	missing := slices.DeleteFunc(slices.Clone(keys), func(key string) bool {
		return slices.ContainsFunc(rows, func(r pipelineRow) bool { return r.EpisodeID == key })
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
		rows = append(rows, pipelineRow{TitleID: string(target.Title), EpisodeID: key, Season: n.season, Number: n.number, File: fileNone})
	}
	return rows, nil
}

// episodeKeys are the episode_id values a target selects; nil selects every row of the title.
func episodeKeys(target rowTarget) []string {
	if target.Movie {
		return []string{movieEpisode}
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
func (s *Service) numbering(ctx context.Context, title domain.TitleID, keys []string) (map[string]episodeNumber, error) {
	numbers := map[string]episodeNumber{}
	if slices.Equal(keys, []string{movieEpisode}) {
		return numbers, nil
	}
	episodes, err := s.catalog.Episodes(ctx, title)
	if errors.Is(err, catalogapi.ErrNotFound) {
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

func applyChange(row *pipelineRow, change pipelineChange, ev event) error {
	f, err := row.facets()
	if err != nil {
		return err
	}
	f.At = ev.At
	change.Apply(&f)
	row.LastEventID, row.UpdatedAt = ev.ID, ev.At
	return row.setFacets(f)
}

// announce tells live views that a projection changed.
func (s *Service) announce(ctx context.Context, projection string, title *domain.TitleID) error {
	return s.events.Publish(ctx, api.ProjectionUpdated{Projection: projection, Title: title})
}

// mayView reports whether viewer may see a title's activity: admins see all, requesters the titles they
// requested, or every requested title with ViewOthersRequests.
func (s *Service) mayView(ctx context.Context, viewer domain.Principal, title domain.TitleID) (bool, error) {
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
func (s *Service) Timeline(ctx context.Context, viewer domain.Principal, title domain.TitleID, p api.Page) ([]api.TimelineEntry, error) {
	allowed, err := s.mayView(ctx, viewer, title)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrTitleHidden
	}
	entries, err := s.repo.timeline(ctx, title, !viewer.Admin, p)
	if err != nil || viewer.Admin {
		return entries, err
	}
	for i := range entries {
		entries[i].Detail = ""
	}
	return entries, nil
}

func (s *Service) visible(ctx context.Context, viewer domain.Principal, titles []domain.TitleID) ([]domain.TitleID, error) {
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

func (s *Service) History(ctx context.Context, f HistoryFilter, p api.Page) ([]api.TimelineEntry, error) {
	return s.repo.History(ctx, f, p)
}
