package request_test

import (
	"net/http"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
)

func TestTitleSeasonsShowWhatCatalogMonitorsAndWhatIsRequested(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series(severanceTmdb, [2]int{1, 1}, [2]int{2, 1}, [2]int{3, 1})
	for _, episode := range episodes[1:] {
		stored, err := h.app.Get[*repositories.CatalogRepository]().Episode(t.Context(), episode)
		if err != nil {
			t.Fatal(err)
		}
		stored.Monitored = false
		h.catalog.PutEpisode(stored)
	}
	h.create(h.other, seasons(severanceTmdb, 3))

	got := decode[dtos.TitleSeasonsResponse](t, h.do(http.MethodGet, requestsPath+"/titles/"+string(title)+"/seasons", nil, h.requester))

	want := []dtos.SeasonStateResponse{
		{Number: 1, Monitored: true, Requested: false},
		{Number: 2, Monitored: false, Requested: false},
		{Number: 3, Monitored: false, Requested: true},
	}
	if !slices.Equal(got.Seasons, want) {
		t.Fatalf("seasons = %+v, want %+v", got.Seasons, want)
	}
	h.create(h.requester, seasons(severanceTmdb, 2))
}

func TestTitleSeasonsOfAnUnknownTitleIsNotFound(t *testing.T) {
	h := newHarness(t)

	rec := h.do(http.MethodGet, requestsPath+"/titles/"+string(domain.NewID[domain.TitleID]())+"/seasons", nil, h.requester)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestTitleSeasonsOfAMovieIsEmpty(t *testing.T) {
	h := newHarness(t)
	title := h.movieTitle(duneTmdb, false)

	got := decode[dtos.TitleSeasonsResponse](t, h.do(http.MethodGet, requestsPath+"/titles/"+string(title)+"/seasons", nil, h.requester))

	if len(got.Seasons) != 0 {
		t.Fatalf("seasons = %+v, want none for a movie", got.Seasons)
	}
}
