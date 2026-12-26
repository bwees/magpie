package services

import (
	"slices"
	"testing"

	"magpie/internal/domain"
)

func TestQueryPlanForSeriesEpisodes(t *testing.T) {
	tvdb := "371980"
	title := domain.Title{Kind: domain.MediaKindSeries, Name: "Severance: Season", External: domain.ExternalIDs{Tmdb: 95396, Tvdb: &tvdb}}
	episode := domain.Episode{Season: 2, Number: 3}
	full := domain.TorznabCaps{TVSearch: true, TVParams: []domain.TorznabParam{domain.ParamQuery, domain.ParamTVDB, domain.ParamSeason, domain.ParamEpisode}, Categories: []int{2000, 5000, 5040}}

	plan, hasID := queryPlan(full, searchTarget{Title: title, Episodes: []domain.Episode{episode}})
	if !hasID || len(plan) != 2 {
		t.Fatalf("plan = %+v, want an ID tier and a title tier", plan)
	}
	byID, byTitle := plan[0], plan[1]
	if byID.Tvdb != tvdb || byID.Tmdb != 0 || *byID.Season != 2 || *byID.Episode != 3 {
		t.Errorf("ID query = %+v, want tvdbid with S02E03 params", byID)
	}
	if byTitle.Query != "Severance Season" || len(byTitle.Categories) != 2 {
		t.Errorf("title query = %+v", byTitle)
	}

	queryOnly := domain.TorznabCaps{TVSearch: true, TVParams: []domain.TorznabParam{domain.ParamQuery}}
	plan, hasID = queryPlan(queryOnly, searchTarget{Title: title, Episodes: []domain.Episode{episode}})
	if hasID || len(plan) != 1 || plan[0].Query != "Severance Season S02E03" || plan[0].Season != nil {
		t.Errorf("plan without params = %+v, want the episode in the query text", plan)
	}

	wholeSeason := []domain.Episode{{Season: 1, Number: 1}, {Season: 1, Number: 2}}
	plan, _ = queryPlan(full, searchTarget{Title: title, Episodes: wholeSeason})
	if *plan[0].Season != 1 || plan[0].Episode != nil {
		t.Errorf("season query = %+v, want season 1 and no episode", plan[0])
	}
}

func TestSeasonTargetsSplitASeriesSearchBySeason(t *testing.T) {
	series := domain.Title{Kind: domain.MediaKindSeries}
	all := []domain.Episode{{Season: 1, Number: 1}, {Season: 1, Number: 2}, {Season: 2, Number: 1}, {Season: 3, Number: 1}, {Season: 3, Number: 2}}
	for name, tc := range map[string]struct {
		picked []domain.Episode
		want   []int
	}{
		"the whole series":            {nil, []int{1, 2, 3}},
		"episodes of seasons 1 and 3": {[]domain.Episode{all[0], all[4]}, []int{1, 3}},
	} {
		seasons := []int{}
		for _, target := range seasonTargets(searchTarget{Title: series, Episodes: tc.picked}, all) {
			seasons = append(seasons, target.Episodes[0].Season)
		}
		if !slices.Equal(seasons, tc.want) {
			t.Errorf("%s: seasons %v, want one target for each of %v", name, seasons, tc.want)
		}
	}
	movie := searchTarget{Title: domain.Title{Kind: domain.MediaKindMovie}}
	if got := seasonTargets(movie, nil); len(got) != 1 || len(got[0].Episodes) != 0 {
		t.Errorf("movie: %+v, want the target as is", got)
	}
}
