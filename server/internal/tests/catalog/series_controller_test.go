package catalog_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/domain"
	"magpie/internal/dtos"
)

const languagesPath = "/api/catalog/languages"

func titlePath(id domain.TitleID) string {
	return titlesPath + "/" + string(id)
}

func TestPatchSeasonSetsItsMonitoring(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)

	rec := h.request(http.MethodPatch, titlePath(title.ID)+"/seasons/1", dtos.UpdateSeasonRequest{Monitored: false}, admin)
	got := decodeJSON[dtos.TitleResponse](t, rec)

	for _, season := range got.Seasons {
		if season.Number != 1 {
			continue
		}
		if season.Monitored || slices.ContainsFunc(season.Episodes, func(e dtos.EpisodeResponse) bool { return e.Monitored }) {
			t.Errorf("season 1 = %+v", season)
		}
	}
	if rec := h.request(http.MethodPatch, titlePath(title.ID)+"/seasons/7", dtos.UpdateSeasonRequest{Monitored: true}, admin); rec.Code != http.StatusNotFound {
		t.Errorf("unknown season status %d", rec.Code)
	}
	if rec := h.request(http.MethodPatch, titlePath(title.ID)+"/seasons/one", dtos.UpdateSeasonRequest{Monitored: true}, admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("non-numeric season status %d", rec.Code)
	}
}

func TestPutScopeMonitoring(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)
	path := titlesPath + "/monitoring"

	empty := dtos.SetScopeMonitoredRequest{Scope: domain.StorageScope{Title: title.ID, Seasons: []int{}}}
	if got := apptest.Problem(t, h.request(http.MethodPut, path, empty, admin)); got.Status != http.StatusUnprocessableEntity || got.Code != "invalid_scope" {
		t.Errorf("empty scope = %+v, want 422 invalid_scope", got)
	}
	seasonTwo := dtos.SetScopeMonitoredRequest{Scope: domain.StorageScope{Title: title.ID, Seasons: []int{2}}}
	if rec := h.request(http.MethodPut, path, seasonTwo, requester); rec.Code != http.StatusForbidden {
		t.Errorf("requester status %d, want 403", rec.Code)
	}
	got := decodeJSON[dtos.TitleResponse](t, h.request(http.MethodPut, path, seasonTwo, admin))
	if !got.Monitored {
		t.Error("the series stopped being monitored")
	}
	for _, season := range got.Seasons {
		if season.Monitored != (season.Number == 1) && season.Number != specials {
			t.Errorf("season %d monitored = %v", season.Number, season.Monitored)
		}
	}
}

func TestPatchEpisodeSetsItsMonitoring(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)
	special, _ := h.repo.EpisodeByNumber(t.Context(), title.ID, specials, 1)

	rec := h.request(http.MethodPatch, titlePath(title.ID)+"/episodes/"+string(special.ID), dtos.UpdateEpisodeRequest{Monitored: true}, admin)
	decodeJSON[dtos.TitleResponse](t, rec)

	if got, _ := h.repo.Episode(t.Context(), special.ID); !got.Monitored {
		t.Error("special not monitored")
	}
	if rec := h.request(http.MethodPatch, titlePath(title.ID)+"/episodes/unknown", dtos.UpdateEpisodeRequest{Monitored: true}, admin); rec.Code != http.StatusNotFound {
		t.Errorf("unknown episode status %d", rec.Code)
	}
}

func TestEpisodeGroupRoutes(t *testing.T) {
	h := newHarness(t)
	const count = 10
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), tmdbSeason(1, count, startOfTest.AddDate(-1, 0, 0)))
	h.tmdb.PutEpisodeGroup(severanceTmdb, splitGroup(count))

	groups := decodeJSON[[]dtos.EpisodeGroupResponse](t, h.request(http.MethodGet, titlePath(title.ID)+"/episode-groups", nil, admin))
	if len(groups) != 1 || groups[0].ID != splitGroupID || groups[0].Type != domain.EpisodeGroupTypeDVD || groups[0].EpisodeCount != count {
		t.Errorf("groups = %+v", groups)
	}

	rec := h.request(http.MethodPut, titlePath(title.ID)+"/episode-group", dtos.SelectEpisodeGroupRequest{GroupID: splitGroupID}, admin)
	if got := decodeJSON[dtos.TitleResponse](t, rec); got.EpisodeGroupID != splitGroupID || len(got.Seasons) != 2 {
		t.Errorf("title = %+v", got)
	}
	if rec := h.request(http.MethodPut, titlePath(title.ID)+"/episode-group", dtos.SelectEpisodeGroupRequest{GroupID: "nope"}, admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown group status %d", rec.Code)
	}
	movie := addMovie(t, h, conclave())
	if rec := h.request(http.MethodGet, titlePath(movie.ID)+"/episode-groups", nil, admin); rec.Code != http.StatusConflict {
		t.Errorf("movie groups status %d", rec.Code)
	}
}

func TestLanguagesRoutes(t *testing.T) {
	h := newHarness(t)

	got := decodeJSON[dtos.WantedLanguagesResponse](t, h.request(http.MethodGet, languagesPath, nil, requester))
	if !slices.Equal(got.Languages, []dtos.WantedLanguageEntry{{Language: "en"}}) {
		t.Errorf("languages = %+v", got.Languages)
	}
	if !slices.Contains(got.Available, dtos.LanguageOptionResponse{Code: "ja", Name: "Japanese"}) {
		t.Errorf("available languages lack Japanese: %d entries", len(got.Available))
	}

	want := []dtos.WantedLanguageEntry{{Language: "es", Forced: true}, {Language: "en", HearingImpaired: true}}
	rec := h.request(http.MethodPut, languagesPath, dtos.UpdateWantedLanguagesRequest{Languages: want}, admin)
	if got := decodeJSON[dtos.WantedLanguagesResponse](t, rec); !slices.Equal(got.Languages, want) {
		t.Errorf("saved = %+v", got.Languages)
	}
	if rec := h.request(http.MethodPut, languagesPath, dtos.UpdateWantedLanguagesRequest{Languages: []dtos.WantedLanguageEntry{}}, admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty list status %d", rec.Code)
	}
	if rec := h.request(http.MethodPut, languagesPath, dtos.UpdateWantedLanguagesRequest{Languages: want}, requester); rec.Code != http.StatusForbidden {
		t.Errorf("requester status %d", rec.Code)
	}
}

func TestTitleLanguagesRoute(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	override := []dtos.WantedLanguageEntry{{Language: "ja"}}

	rec := h.request(http.MethodPut, titlePath(title.ID)+"/languages", dtos.UpdateTitleLanguagesRequest{Languages: &override}, admin)
	if got := decodeJSON[dtos.TitleResponse](t, rec); got.LanguagesOverride == nil || !slices.Equal(*got.LanguagesOverride, override) {
		t.Errorf("override = %+v", got.LanguagesOverride)
	}

	rec = h.request(http.MethodPut, titlePath(title.ID)+"/languages", dtos.UpdateTitleLanguagesRequest{}, admin)
	if got := decodeJSON[dtos.TitleResponse](t, rec); got.LanguagesOverride != nil {
		t.Errorf("override after clearing = %+v", got.LanguagesOverride)
	}
	if got, _ := h.repo.WantedLanguages(t.Context(), title.ID); !slices.Equal(got, []domain.WantedLanguage{{Language: "en"}}) {
		t.Errorf("WantedLanguages = %+v", got)
	}
}

func TestSeriesRoutesRefuseRequesters(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)
	episode, _ := h.repo.EpisodeByNumber(t.Context(), title.ID, 1, 1)
	path := titlePath(title.ID)

	for name, status := range map[string]int{
		"season":    h.request(http.MethodPatch, path+"/seasons/"+strconv.Itoa(1), dtos.UpdateSeasonRequest{}, requester).Code,
		"episode":   h.request(http.MethodPatch, path+"/episodes/"+string(episode.ID), dtos.UpdateEpisodeRequest{}, requester).Code,
		"group":     h.request(http.MethodPut, path+"/episode-group", dtos.SelectEpisodeGroupRequest{}, requester).Code,
		"languages": h.request(http.MethodPut, path+"/languages", dtos.UpdateTitleLanguagesRequest{}, requester).Code,
	} {
		if status != http.StatusForbidden {
			t.Errorf("%s: status %d", name, status)
		}
	}
}

func TestListedSeriesCarryTheirSeasonsWantedEpisodesAndNextAiring(t *testing.T) {
	h := newHarness(t)
	upcoming := tmdbSeason(3, episodesPerSeas, startOfTest.Add(week))
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), append(airedSeasons(), upcoming)...)
	movie := addMovie(t, h, conclave())

	got := decodeJSON[[]dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+"?kind=SERIES", nil, requester))
	if len(got) != 1 || got[0].ID != title.ID {
		t.Fatalf("series = %+v, want the one series", got)
	}
	wanted := len(episodeIDs(h.episodes(title.ID), func(e domain.Episode) bool { return e.Monitored && e.Released }))
	series := got[0]
	if series.SeasonCount != 3 || series.WantedEpisodeCount != wanted || wanted == 0 {
		t.Errorf("seasons %d, wanted %d; want 3 and %d", series.SeasonCount, series.WantedEpisodeCount, wanted)
	}
	next := series.NextEpisode
	if next == nil || next.Season != 3 || next.Number != 1 || !next.AirDate.Equal(startOfTest.Add(week)) {
		t.Errorf("next episode = %+v, want S03E01 a week out", next)
	}

	byID := decodeJSON[[]dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+"?ids="+string(movie.ID), nil, requester))
	if len(byID) != 1 || byID[0].ID != movie.ID || byID[0].NextEpisode != nil || byID[0].SeasonCount != 0 {
		t.Errorf("by ID = %+v, want only the movie without a series summary", byID)
	}
	byYear := decodeJSON[[]dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+"?sort=YEAR", nil, requester))
	if len(byYear) != 2 || byYear[0].Year < byYear[1].Year {
		t.Errorf("by year = %+v, want newest first", byYear)
	}
	byNextAiring := decodeJSON[[]dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+"?sort=NEXT_AIRING", nil, requester))
	if len(byNextAiring) != 2 || byNextAiring[0].ID != title.ID {
		t.Errorf("by next airing = %+v, want the series with an upcoming episode before the movie", byNextAiring)
	}
}

func TestRefreshingASeriesIsQueued(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)

	rec := h.request(http.MethodPost, titlePath(title.ID)+"/refresh", nil, admin)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}
