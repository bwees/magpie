package catalog_test

import (
	"context"
	"errors"
	"image"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset/apperr"
)

const (
	titlesPath   = "/api/catalog/titles"
	discoverPath = "/api/catalog/discover"
	imagesPath   = "/api/catalog/images/"
	settingsPath = "/api/catalog/settings"
)

// Seed catalog #12.
func TestPatchProfilePublishesProfileChanged(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())

	rec := h.request(http.MethodPatch, titlesPath+"/"+string(title.ID), dtos.UpdateTitleRequest{ProfileID: ptr(profileQ)}, admin)
	got := decodeJSON[dtos.TitleResponse](t, rec)

	if got.ProfileID != profileQ {
		t.Errorf("profileId = %q", got.ProfileID)
	}
	changed := h.app.Events[events.ProfileChanged]()
	if len(changed) != 1 || changed[0] != (events.ProfileChanged{Title: title.ID, From: profileP, To: profileQ}) {
		t.Errorf("ProfileChanged = %+v", changed)
	}
}

func TestPatchMonitoredPublishesMonitoringChanged(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())

	rec := h.request(http.MethodPatch, titlesPath+"/"+string(title.ID), dtos.UpdateTitleRequest{Monitored: ptr(false)}, admin)
	if got := decodeJSON[dtos.TitleResponse](t, rec); got.Monitored {
		t.Error("still monitored")
	}
	changed := h.app.Events[events.MonitoringChanged]()
	if len(changed) != 1 || changed[0].Movie == nil || *changed[0].Movie {
		t.Errorf("MonitoringChanged = %+v", changed)
	}
	if profile := h.app.Events[events.ProfileChanged](); len(profile) != 0 {
		t.Errorf("ProfileChanged = %+v without a profile change", profile)
	}
}

func TestAdminRoutesRefuseRequesters(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	path := titlesPath + "/" + string(title.ID)

	for _, rec := range []struct {
		name   string
		status int
	}{
		{"patch", h.request(http.MethodPatch, path, dtos.UpdateTitleRequest{Monitored: ptr(false)}, requester).Code},
		{"delete", h.request(http.MethodDelete, path, nil, requester).Code},
		{"refresh", h.request(http.MethodPost, path+"/refresh", nil, requester).Code},
		{"signed out", h.request(http.MethodPatch, path, dtos.UpdateTitleRequest{Monitored: ptr(false)}, nil).Code},
	} {
		if rec.status != http.StatusForbidden && rec.status != http.StatusUnauthorized {
			t.Errorf("%s: status %d", rec.name, rec.status)
		}
	}
}

// Seed catalog #16.
func TestDeleteRemovesRowsAndImagesAndPublishesTitleRemoved(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	poster := h.image(title.ID, domain.ImageKindPoster).LocalPath

	rec := h.request(http.MethodDelete, titlesPath+"/"+string(title.ID)+"?deleteFiles=true", nil, admin)
	decodeJSON[dtos.RemoveTitleResponse](t, rec)

	if _, err := h.repo.Title(context.Background(), title.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("title still readable: %v", err)
	}
	if _, err := h.repo.ImagePath(context.Background(), title.ID, domain.ImageKindPoster); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("image row still there: %v", err)
	}
	if _, err := os.Stat(poster); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("image file still there: %v", err)
	}
	removed := h.app.Events[events.TitleRemoved]()
	if len(removed) != 1 || removed[0] != (events.TitleRemoved{Title: title.ID, DeleteFiles: true}) {
		t.Errorf("TitleRemoved = %+v", removed)
	}
	if rec := h.request(http.MethodDelete, titlesPath+"/"+string(title.ID), nil, admin); rec.Code != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", rec.Code)
	}
}

func TestGetTitleReturnsTheTitleWithImageURLs(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())

	got := decodeJSON[dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+"/"+string(title.ID), nil, requester))

	if got.Name != "Conclave" || got.Overview == "" || got.TmdbID != conclaveTmdb || len(got.Seasons) != 0 {
		t.Errorf("title = %+v", got)
	}
	if got.Images.Poster == nil || *got.Images.Poster != imagesPath+string(title.ID)+"/"+domain.ImageKindPoster || got.Images.Logo != nil {
		t.Errorf("images = %+v", got.Images)
	}
	if rec := h.request(http.MethodGet, titlesPath+"/"+string(domain.NewID[domain.TitleID]()), nil, requester); rec.Code != http.StatusNotFound {
		t.Errorf("unknown title = %d, want 404", rec.Code)
	}
}

func TestListTitlesSearchesAndFilters(t *testing.T) {
	h := newHarness(t)
	addMovie(t, h, conclave())

	cases := []struct {
		query string
		want  int
	}{
		{"", 1},
		{"?q=concl", 1},
		{"?q=dune", 0},
		{"?kind=SERIES", 0},
		{"?monitored=true&released=false&sort=ADDED", 1},
	}
	for _, tc := range cases {
		got := decodeJSON[[]dtos.TitleResponse](t, h.request(http.MethodGet, titlesPath+tc.query, nil, requester))
		if len(got) != tc.want {
			t.Errorf("%s: %d titles, want %d", tc.query, len(got), tc.want)
		}
	}
	for _, bad := range []string{"?kind=SHOW", "?monitored=maybe", "?sort=RATING"} {
		if rec := h.request(http.MethodGet, titlesPath+bad, nil, requester); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", bad, rec.Code)
		}
	}
}

func TestDiscoverMarksLibraryTitlesAndListsTrendingForAnEmptyQuery(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	other := clients.TmdbSearchItem{ID: 1, Kind: domain.MediaKindSeries, Name: "Severance", Year: 2022, PosterPath: "/s.jpg"}
	h.tmdb.SetTrending(other)

	trending := decodeJSON[dtos.DiscoverResponse](t, h.request(http.MethodGet, discoverPath, nil, requester))
	if !trending.Trending || len(trending.Items) != 1 || trending.Items[0].InLibrary {
		t.Errorf("trending = %+v", trending)
	}
	if url := trending.Items[0].PosterURL; url == nil || *url != fakes.FakeImageHost+"w342/s.jpg" {
		t.Errorf("posterUrl = %v", url)
	}

	found := decodeJSON[dtos.DiscoverResponse](t, h.request(http.MethodGet, discoverPath+"?q=conclave", nil, requester))
	if found.Trending || len(found.Items) != 1 || !found.Items[0].InLibrary || found.Items[0].TitleID == nil || *found.Items[0].TitleID != title.ID {
		t.Errorf("search = %+v", found)
	}
}

func TestDiscoverDetailReadsTheLibraryOrTmdb(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	putSeries(h, severanceSeries(airedSeasons()...))

	tracked := decodeJSON[dtos.DiscoverDetailResponse](t, h.request(http.MethodGet, discoverPath+"/MOVIE/"+strconv.Itoa(int(conclaveTmdb)), nil, requester))
	wantPoster := imagesPath + string(title.ID) + "/" + domain.ImageKindPoster
	if !tracked.InLibrary || tracked.Name != "Conclave" || tracked.PosterURL == nil || *tracked.PosterURL != wantPoster || len(tracked.Seasons) != 0 {
		t.Errorf("tracked movie = %+v", tracked)
	}

	series := decodeJSON[dtos.DiscoverDetailResponse](t, h.request(http.MethodGet, discoverPath+"/SERIES/"+strconv.Itoa(int(severanceTmdb)), nil, requester))
	if series.InLibrary || series.Name != "Severance" || len(series.Seasons) != len(airedSeasons()) || series.Seasons[1].EpisodeCount != episodesPerSeas {
		t.Errorf("series from TMDB = %+v", series)
	}

	if rec := h.request(http.MethodGet, discoverPath+"/SERIES/1", nil, requester); rec.Code != http.StatusNotFound {
		t.Errorf("unknown TMDB ID = %d, want 404", rec.Code)
	}
	if rec := h.request(http.MethodGet, discoverPath+"/PERSON/1", nil, requester); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown kind = %d, want 422", rec.Code)
	}
}

func TestDiscoverReportsTmdbUnavailable(t *testing.T) {
	h := newHarness(t)
	h.tmdb.FailAlways(fakes.TMDBSearch, clients.ErrTmdbUnavailable)

	rec := h.request(http.MethodGet, discoverPath+"?q=dune", nil, requester)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "tmdb_unavailable") {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestImagesAreServedResized(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	path := imagesPath + string(title.ID) + "/" + domain.ImageKindPoster

	cases := []struct {
		query string
		width int
	}{
		{"", posterWidth},
		{"?w=100", 154},
		{"?w=342", 342},
		{"?w=2000", posterWidth},
	}
	for _, tc := range cases {
		rec := h.request(http.MethodGet, path+tc.query, nil, requester)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", tc.query, rec.Code, rec.Body)
		}
		cfg, _, err := image.DecodeConfig(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != tc.width || cfg.Height != tc.width*posterHeight/posterWidth {
			t.Errorf("%s: %dx%d, want width %d", tc.query, cfg.Width, cfg.Height, tc.width)
		}
	}
	rec := h.request(http.MethodGet, path+"?w=342", nil, requester)
	if got := rec.Header(); got.Get("Cache-Control") != "public, max-age=86400" || got.Get("ETag") == "" || got.Get("Content-Type") != "image/jpeg" {
		t.Errorf("headers = %v, want a JPEG that the browser keeps for a day", got)
	}
	if rec := h.request(http.MethodGet, imagesPath+string(title.ID)+"/"+domain.ImageKindLogo, nil, requester); rec.Code != http.StatusNotFound {
		t.Errorf("uncached logo = %d, want 404", rec.Code)
	}
	if rec := h.request(http.MethodGet, path+"?w=-4", nil, requester); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("negative width = %d, want 422", rec.Code)
	}
}

func TestSettingsRoundTripAndValidate(t *testing.T) {
	h := newHarness(t)

	got := decodeJSON[dtos.CatalogSettingsResponse](t, h.request(http.MethodGet, settingsPath, nil, requester))
	if got.Language != services.DefaultMetadataLanguage || got.ReleaseRegion != services.DefaultReleaseRegion {
		t.Errorf("defaults = %+v", got)
	}

	update := dtos.UpdateCatalogSettingsRequest{Language: "pt-BR", ReleaseRegion: "BR"}
	decodeJSON[dtos.CatalogSettingsResponse](t, h.request(http.MethodPut, settingsPath, update, admin))
	got = decodeJSON[dtos.CatalogSettingsResponse](t, h.request(http.MethodGet, settingsPath, nil, requester))
	if got.Language != update.Language || got.ReleaseRegion != update.ReleaseRegion {
		t.Errorf("after PUT = %+v", got)
	}

	bad := dtos.UpdateCatalogSettingsRequest{Language: "english", ReleaseRegion: "BR"}
	if rec := h.request(http.MethodPut, settingsPath, bad, admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid language = %d, want 422", rec.Code)
	}
}

func TestAttributionCarriesTheTmdbNoticeAndLogo(t *testing.T) {
	h := newHarness(t)
	got := decodeJSON[dtos.AttributionResponse](t, h.request(http.MethodGet, "/api/catalog/attribution", nil, requester))
	if got.Notice != "This product uses the TMDB API but is not endorsed or certified by TMDB." {
		t.Errorf("notice = %q", got.Notice)
	}
	if !strings.HasPrefix(got.LogoURL, "data:image/svg+xml;base64,") {
		t.Errorf("logo = %.40q", got.LogoURL)
	}
}

func TestRefreshQueuesAJob(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())

	before := h.tmdb.Called(fakes.TMDBMovie)
	rec := h.request(http.MethodPost, titlesPath+"/"+string(title.ID)+"/refresh", nil, admin)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	h.app.Settle()
	if h.tmdb.Called(fakes.TMDBMovie) != before+1 {
		t.Error("refresh job did not read TMDB")
	}
}
