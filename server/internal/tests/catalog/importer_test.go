package catalog_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
)

const (
	importedTvdb  = "123"
	refreshedTvdb = "456"
	sonarrSource  = domain.SourceKey("sonarr:12")
	dvdGroupID    = "dvd-order"
)

var importedAt = time.Date(2023, 5, 1, 0, 0, 0, 0, time.UTC)

func importTitles(h *harness, in ...domain.ImportTitle) domain.ImportedTitles {
	h.t.Helper()
	got, err := h.service.ImportTitles(context.Background(), in)
	if err != nil {
		h.t.Fatal(err)
	}
	return got
}

func TestAResumedImportKeepsItsIDsAndAddsOnlyTheNewSources(t *testing.T) {
	h := newHarness(t)
	h.tmdb.PutMovie(conclave())
	h.tmdb.PutMovie(anora())
	seasons := airedSeasons()
	putSeries(h, severanceSeries(seasons...), seasons...)
	movie := domain.ImportTitle{Source: "radarr:40", Kind: domain.MediaKindMovie, Tmdb: conclaveTmdb, Monitored: true, AddedAt: importedAt}
	newMovie := movie
	newMovie.Source, newMovie.Tmdb = "radarr:41", anoraTmdb
	series := domain.ImportTitle{
		Source: sonarrSource, Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Monitored: true, AddedAt: importedAt,
		Episodes: []domain.ImportEpisode{
			{Source: "sonarr:episode:1", Season: 1, Number: 1, Monitored: true},
			{Source: "sonarr:episode:2", Season: 1, Number: 2},
			{Source: "sonarr:episode:3", Season: 2, Number: 1, Monitored: true},
			{Source: "sonarr:episode:4", Season: 9, Number: 1, Monitored: true}, // TMDB does not have it
		},
	}
	// Sonarr can have two series for one TMDB title.
	split := domain.ImportTitle{Source: "sonarr:13", Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Monitored: true, AddedAt: importedAt}

	first := importTitles(h, movie, series, split)
	resumed := importTitles(h, movie, series, split, newMovie)

	seriesID := first.Titles[sonarrSource]
	if len(first.Titles) != 3 || first.Titles[split.Source] != seriesID || first.Titles[movie.Source] == seriesID {
		t.Errorf("titles = %v, want one for the movie and one for both series", first.Titles)
	}
	wantEpisodes := map[domain.SourceKey]domain.EpisodeID{}
	for _, e := range series.Episodes[:3] {
		stored, err := h.repo.EpisodeByNumber(context.Background(), seriesID, e.Season, e.Number)
		if err != nil {
			t.Fatal(err)
		}
		wantEpisodes[e.Source] = stored.ID
	}
	if !maps.Equal(first.Episodes, wantEpisodes) || !maps.Equal(resumed.Episodes, wantEpisodes) {
		t.Errorf("episodes = %v, then %v, want %v", first.Episodes, resumed.Episodes, wantEpisodes)
	}
	added := resumed.Titles[newMovie.Source]
	if added == "" || added == first.Titles[movie.Source] {
		t.Errorf("new movie = %q, want its own ID", added)
	}
	delete(resumed.Titles, newMovie.Source)
	if !maps.Equal(resumed.Titles, first.Titles) {
		t.Errorf("resumed titles = %v, want %v", resumed.Titles, first.Titles)
	}
}

// Seed catalog #11.
func TestImportedTvdbIDIsKeptUntilTmdbHasOne(t *testing.T) {
	h := newHarness(t)
	seasons := airedSeasons()
	putSeries(h, severanceSeries(seasons...), seasons...)
	in := domain.ImportTitle{
		Source: sonarrSource, Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Monitored: true,
		External: domain.ExternalIDs{Tmdb: severanceTmdb, Tvdb: ptr(importedTvdb)}, AddedAt: importedAt,
	}

	first := importTitles(h, in)
	id := first.Titles[sonarrSource]
	title, err := h.repo.Title(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if title.External.Tvdb == nil || *title.External.Tvdb != importedTvdb || h.idSource(id) != repositories.ExternalIDSourceImport || title.Origin != domain.OriginMigration {
		t.Fatalf("title = %+v, want tvdb %s from IMPORT with origin MIGRATION", title, importedTvdb)
	}
	added := h.app.Events[events.TitleAdded]()
	if len(added) != 1 || added[0].Origin != domain.OriginMigration || added[0].Title != id {
		t.Fatalf("TitleAdded = %+v, want one with origin MIGRATION", added)
	}

	again := importTitles(h, in)
	if again.Titles[sonarrSource] != id || len(h.app.Events[events.TitleAdded]()) != 1 {
		t.Fatalf("second import gave %s and %d TitleAdded, want %s and 1", again.Titles[sonarrSource], len(h.app.Events[events.TitleAdded]()), id)
	}

	series := severanceSeries(seasons...)
	series.External.Tvdb = ptr(refreshedTvdb)
	h.tmdb.PutSeries(series)
	if err := h.service.RefreshTitle(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	title, err = h.repo.Title(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if title.External.Tvdb == nil || *title.External.Tvdb != refreshedTvdb || h.idSource(id) != repositories.ExternalIDSourceTMDB {
		t.Fatalf("after refresh = %+v, want tvdb %s from TMDB", title.External, refreshedTvdb)
	}
}

func TestImportedSeriesKeepsEpisodeMonitoringAndIsNotOfferedForSearch(t *testing.T) {
	h := newHarness(t)
	seasons := airedSeasons()
	putSeries(h, severanceSeries(seasons...), seasons...)
	profile := domain.NewID[domain.ProfileID]()
	in := domain.ImportTitle{
		Source: sonarrSource, Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Profile: profile, Monitored: true,
		AddedAt: importedAt,
		Episodes: []domain.ImportEpisode{
			{Source: "sonarr:episode:1", Season: 1, Number: 1, Monitored: true},
			{Source: "sonarr:episode:2", Season: 1, Number: 2, Monitored: false},
			{Source: "sonarr:episode:4", Season: 2, Number: 1, Monitored: false},
		},
	}

	got := importTitles(h, in)
	view := h.view(got.Titles[sonarrSource])
	if view.Profile != profile || !view.AddedAt.Equal(importedAt) {
		t.Fatalf("title = profile %s added %s, want %s and %s", view.Profile, view.AddedAt, profile, importedAt)
	}
	monitoredIDs := episodeIDs(h.episodes(view.ID), monitored)
	if !slices.Equal(monitoredIDs, []domain.EpisodeID{got.Episodes["sonarr:episode:1"]}) {
		t.Fatalf("monitored = %v, want only S01E01 (%s)", monitoredIDs, got.Episodes["sonarr:episode:1"])
	}
	if flags := seasonMonitoring(view); !flags[1] || flags[2] {
		t.Fatalf("seasons = %v, want only season 1 monitored", flags)
	}
	added := h.app.Events[events.TitleAdded]()
	if len(added) != 1 || !slices.Equal(added[0].Monitored, monitoredIDs) || added[0].Profile != profile {
		t.Fatalf("TitleAdded = %+v, want monitored %v on profile %s", added, monitoredIDs, profile)
	}
}

func TestImportedAliasesOutliveARefresh(t *testing.T) {
	h := newHarness(t)
	seasons := airedSeasons()
	series := severanceSeries(seasons...)
	series.AlternativeTitles = []string{"Severed"}
	putSeries(h, series, seasons...)
	in := domain.ImportTitle{Source: sonarrSource, Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Aliases: []string{"Severance (US)", "severed"}}

	id := importTitles(h, in).Titles[sonarrSource]
	if err := h.service.RefreshTitle(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	title, err := h.repo.Title(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Severed", "Severance (US)"}; !slices.Equal(title.Aliases, want) {
		t.Fatalf("aliases = %v, want %v", title.Aliases, want)
	}
}

func TestImportedSeriesUsesTheConfirmedEpisodeGroup(t *testing.T) {
	h := newHarness(t)
	seasons := airedSeasons()
	putSeries(h, severanceSeries(seasons...), seasons...)
	h.tmdb.PutEpisodeGroup(severanceTmdb, clients.TmdbEpisodeGroup{
		ID: dvdGroupID, Type: clients.TmdbGroupDVD,
		Groups: []clients.TmdbEpisodeGroupSeason{{Order: 1, Episodes: []clients.TmdbEpisodeGroupEntry{
			{Episode: 102, Order: 0}, {Episode: 101, Order: 1},
		}}},
	})
	in := domain.ImportTitle{
		Source: sonarrSource, Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Monitored: true,
		EpisodeGroup: ptr(dvdGroupID),
		Episodes:     []domain.ImportEpisode{{Source: "sonarr:episode:1", Season: 1, Number: 1, Monitored: true}},
	}

	got := importTitles(h, in)
	episode, err := h.repo.Episode(context.Background(), got.Episodes["sonarr:episode:1"])
	if err != nil {
		t.Fatal(err)
	}
	if episode.AiredSeason != 1 || episode.AiredNumber != 2 || !episode.Monitored {
		t.Fatalf("group S01E01 = %+v, want aired S01E02, monitored", episode)
	}
	if view := h.view(got.Titles[sonarrSource]); view.EpisodeGroupID != dvdGroupID {
		t.Fatalf("episode group = %q, want %q", view.EpisodeGroupID, dvdGroupID)
	}
}
