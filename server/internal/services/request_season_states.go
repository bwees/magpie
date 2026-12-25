package services

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// SeasonState is what a requester needs to know to request one season of a tracked series.
type SeasonState struct {
	Number int
	// Monitored is true when Catalog monitors every episode of the season.
	Monitored bool
	// Requested is true when an open request of any user covers the season.
	Requested bool
}

// SeasonStates returns each season of a tracked series in number order. A movie has no seasons.
func (s *RequestService) SeasonStates(ctx context.Context, id domain.TitleID) ([]SeasonState, error) {
	title, err := s.catalog.Title(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, domain.ErrTitleNotFound
	}
	if err != nil {
		return nil, err
	}
	if title.Kind != domain.MediaKindSeries {
		return []SeasonState{}, nil
	}
	episodes, err := s.catalog.Episodes(ctx, id)
	if err != nil {
		return nil, err
	}
	kind, tmdb := title.Kind, title.External.Tmdb
	open, err := s.requests.Requests(ctx, repositories.RequestFilter{Statuses: openStatuses, Kind: &kind, Tmdb: &tmdb})
	if err != nil {
		return nil, err
	}
	bySeason := map[int][]domain.Episode{}
	for _, episode := range episodes {
		bySeason[episode.Season] = append(bySeason[episode.Season], episode)
	}
	states := make([]SeasonState, 0, len(bySeason))
	for number, inSeason := range bySeason {
		asked := NewRequest{Kind: kind, Tmdb: tmdb, Scope: domain.ScopeSeasons, Seasons: []int{number}}
		states = append(states, SeasonState{
			Number:    number,
			Monitored: allMonitored(inSeason),
			Requested: slices.ContainsFunc(open, func(row models.RequestRow) bool { return covers(row, asked) }),
		})
	}
	slices.SortFunc(states, func(a, b SeasonState) int { return cmp.Compare(a.Number, b.Number) })
	return states, nil
}
