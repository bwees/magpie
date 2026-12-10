package activity

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	requestsapi "magpie/internal/requests/api"
)

// The pipeline read model. The projection stores what each event did to each movie and episode; Catalog
// decides which episodes are wanted. Reads ask Catalog at read time, so a monitoring or release change
// counts at once, even for rows the projection keeps.

// Pipeline returns one title's rows with Catalog's wanted flags and the live progress.
func (s *Service) Pipeline(ctx context.Context, viewer domain.Principal, title domain.TitleID) ([]api.PipelineRow, error) {
	allowed, err := s.mayView(ctx, viewer, title)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrTitleHidden
	}
	rows, err := s.repo.Pipeline(ctx, title)
	if err != nil {
		return nil, err
	}
	if err := s.present(ctx, viewer, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// TitleStages returns the summary row of each title the viewer may see.
func (s *Service) TitleStages(ctx context.Context, viewer domain.Principal, titles []domain.TitleID) (map[domain.TitleID]api.PipelineRow, error) {
	visible, err := s.visible(ctx, viewer, titles)
	if err != nil {
		return nil, err
	}
	return s.summaries(ctx, viewer, visible)
}

// ActivePipeline returns the rows in "Live now" that the viewer may see.
func (s *Service) ActivePipeline(ctx context.Context, viewer domain.Principal) ([]api.PipelineRow, error) {
	rows, err := s.repo.ActivePipeline(ctx, api.MaxPageLimit)
	if err != nil {
		return nil, err
	}
	if !viewer.Admin {
		visible, err := s.visible(ctx, viewer, titlesOf(rows))
		if err != nil {
			return nil, err
		}
		rows = slices.DeleteFunc(rows, func(row api.PipelineRow) bool { return !slices.Contains(visible, row.Title) })
	}
	if err := s.present(ctx, viewer, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// RecentStages returns the summary row of up to limit titles the viewer may see, most recently changed
// first. Requesters' titles are found among the latest scanLimit.
func (s *Service) RecentStages(ctx context.Context, viewer domain.Principal, limit, scanLimit int) ([]api.PipelineRow, error) {
	scan := limit
	if !viewer.Admin {
		scan = scanLimit
	}
	recent, err := s.repo.RecentTitles(ctx, scan)
	if err != nil {
		return nil, err
	}
	visible, err := s.visible(ctx, viewer, recent)
	if err != nil {
		return nil, err
	}
	visible = visible[:min(limit, len(visible))]
	stages, err := s.summaries(ctx, viewer, visible)
	if err != nil {
		return nil, err
	}
	rows := make([]api.PipelineRow, 0, len(visible))
	for _, title := range visible {
		if row, ok := stages[title]; ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// RequestStages returns the summary row of each request the viewer made (or any request, for an admin),
// over the episodes in the request's seasons. Requests without a Title yet, and unknown requests, are absent.
func (s *Service) RequestStages(ctx context.Context, viewer domain.Principal, ids []domain.RequestID) (map[domain.RequestID]api.PipelineRow, error) {
	stages := map[domain.RequestID]api.PipelineRow{}
	for _, id := range ids {
		request, err := s.requests.Request(ctx, id)
		if errors.Is(err, requestsapi.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if request.Title == nil || (!viewer.Admin && request.User != viewer.User) {
			continue
		}
		scope := catalogapi.WantedScope{Title: *request.Title}
		if request.Scope == requestsapi.ScopeSeasons {
			scope.Seasons = request.Seasons
		}
		row, ok, err := s.scopedSummary(ctx, viewer, scope)
		if err != nil {
			return nil, err
		}
		if ok {
			stages[id] = row
		}
	}
	return stages, nil
}

// summaries picks each title's summary row over all its seasons.
func (s *Service) summaries(ctx context.Context, viewer domain.Principal, titles []domain.TitleID) (map[domain.TitleID]api.PipelineRow, error) {
	byTitle, err := s.repo.PipelineOf(ctx, titles)
	if err != nil {
		return nil, err
	}
	wanted, err := s.wantedOf(ctx, scopesOf(titles))
	if err != nil {
		return nil, err
	}
	stages := map[domain.TitleID]api.PipelineRow{}
	for title, rows := range byTitle {
		markWanted(rows, wanted)
		if row, ok := summaryOf(rows, nil); ok {
			s.finish(viewer, &row)
			stages[title] = row
		}
	}
	return stages, nil
}

// scopedSummary picks the summary row of one title, kept to the scope's seasons.
func (s *Service) scopedSummary(ctx context.Context, viewer domain.Principal, scope catalogapi.WantedScope) (api.PipelineRow, bool, error) {
	rows, err := s.repo.Pipeline(ctx, scope.Title)
	if err != nil {
		return api.PipelineRow{}, false, err
	}
	wanted, err := s.wantedOf(ctx, []catalogapi.WantedScope{scope})
	if err != nil {
		return api.PipelineRow{}, false, err
	}
	markWanted(rows, wanted)
	row, ok := summaryOf(rows, scope.Seasons)
	if ok {
		s.finish(viewer, &row)
	}
	return row, ok, nil
}

// present marks the rows wanted as Catalog says and adds what the viewer may see of the live progress.
func (s *Service) present(ctx context.Context, viewer domain.Principal, rows []api.PipelineRow) error {
	wanted, err := s.wantedOf(ctx, scopesOf(titlesOf(rows)))
	if err != nil {
		return err
	}
	markWanted(rows, wanted)
	for i := range rows {
		s.finish(viewer, &rows[i])
	}
	return nil
}

// finish adds the live progress and hides the release names and agents from requesters, as the timeline does.
func (s *Service) finish(viewer domain.Principal, row *api.PipelineRow) {
	s.live.overlay(row)
	if viewer.Admin {
		return
	}
	for _, step := range []*api.Step{&row.Steps.Download, &row.Steps.Import, &row.Steps.Subtitles, &row.Steps.Transcode} {
		step.Release, step.Agent = "", nil
	}
}

func (s *Service) wantedOf(ctx context.Context, scopes []catalogapi.WantedScope) (map[domain.TitleID][]domain.EpisodeID, error) {
	if len(scopes) == 0 {
		return map[domain.TitleID][]domain.EpisodeID{}, nil
	}
	return s.catalog.WantedEpisodeIDs(ctx, scopes)
}

// titlesOf lists the rows' titles, each once, in row order.
func titlesOf(rows []api.PipelineRow) []domain.TitleID {
	var titles []domain.TitleID
	for _, row := range rows {
		if !slices.Contains(titles, row.Title) {
			titles = append(titles, row.Title)
		}
	}
	return titles
}

func scopesOf(titles []domain.TitleID) []catalogapi.WantedScope {
	scopes := make([]catalogapi.WantedScope, 0, len(titles))
	for _, title := range titles {
		scopes = append(scopes, catalogapi.WantedScope{Title: title})
	}
	return scopes
}

// markWanted sets each episode row's Wanted from Catalog's wanted episodes. A movie row keeps the
// projection's monitoring flag, and so do the rows of a title Catalog no longer knows.
func markWanted(rows []api.PipelineRow, wanted map[domain.TitleID][]domain.EpisodeID) {
	for i := range rows {
		episodes, known := wanted[rows[i].Title]
		if known && rows[i].Episode != nil {
			rows[i].Wanted = slices.Contains(episodes, *rows[i].Episode)
		}
	}
}

// summaryOf picks the least-advanced wanted row, first in season/number order on ties. When no row is
// wanted, every row counts. seasons keeps the rows of those seasons; empty keeps all. ok is false when no
// row is left.
func summaryOf(rows []api.PipelineRow, seasons []int) (api.PipelineRow, bool) {
	if len(seasons) > 0 {
		rows = slices.DeleteFunc(slices.Clone(rows), func(r api.PipelineRow) bool { return !slices.Contains(seasons, r.Season) })
	}
	if wanted := slices.DeleteFunc(slices.Clone(rows), func(r api.PipelineRow) bool { return !r.Wanted }); len(wanted) > 0 {
		rows = wanted
	}
	if len(rows) == 0 {
		return api.PipelineRow{}, false
	}
	return slices.MinFunc(rows, func(a, b api.PipelineRow) int {
		return cmp.Compare(slices.Index(api.Stages(), a.Stage), slices.Index(api.Stages(), b.Stage))
	}), true
}
