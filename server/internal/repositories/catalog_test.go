package repositories_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/apperr"
)

// catalogWorld has three movies and two series. Severance uses an episode group: its S02E01 aired as S01E03.
type catalogWorld struct {
	repo                                         *repositories.CatalogRepository
	duneOld, duneNew, arrival, severance, unseen domain.Title
	s1e1, s1e2, s2e1, s2e2                       domain.Episode
	global, override                             []domain.WantedLanguage
}

const catalogPoster = "/data/images/dune-2021/poster.jpg"

func newCatalogWorld(t *testing.T) catalogWorld {
	t.Helper()
	d := databasetest.Open(t)
	stored := seeds.NewCatalog(t, d)
	title := func(kind domain.MediaKind, name string, year int, tmdb domain.TmdbID, monitored, released bool) domain.Title {
		x := domain.Title{
			ID: domain.NewID[domain.TitleID](), Kind: kind, External: domain.ExternalIDs{Tmdb: tmdb}, Name: name, Year: year,
			Origin: domain.OriginManual, Monitored: monitored, Released: released,
		}
		stored.PutTitle(x)
		return x
	}
	episode := func(series domain.Title, season, number, airedSeason, airedNumber int, monitored, released bool) domain.Episode {
		e := domain.Episode{
			ID: domain.NewID[domain.EpisodeID](), Title: series.ID, Season: season, Number: number,
			AiredSeason: airedSeason, AiredNumber: airedNumber, Monitored: monitored, Released: released,
		}
		stored.PutEpisode(e)
		return e
	}
	w := catalogWorld{
		repo:      repositories.NewCatalogRepository(d),
		severance: title(domain.MediaKindSeries, "Severance", 2022, 95396, true, true),
		duneNew:   title(domain.MediaKindMovie, "Dune", 2021, 438631, true, true),
		arrival:   title(domain.MediaKindMovie, "Arrival", 2016, 329865, true, false),
		duneOld:   title(domain.MediaKindMovie, "Dune", 1984, 841, false, false),
		unseen:    title(domain.MediaKindSeries, "Pluribus", 2025, 225171, false, true),
		global:    []domain.WantedLanguage{{Language: "en"}, {Language: "es", Forced: true}},
		override:  []domain.WantedLanguage{{Language: "ja"}, {Language: "en", HearingImpaired: true}},
	}
	w.s2e2 = episode(w.severance, 2, 2, 1, 4, true, false)
	w.s1e2 = episode(w.severance, 1, 2, 1, 2, false, true)
	w.s2e1 = episode(w.severance, 2, 1, 1, 3, true, true)
	w.s1e1 = episode(w.severance, 1, 1, 1, 1, true, true)
	episode(w.unseen, 1, 1, 1, 1, true, true)
	stored.PutImage(w.duneNew.ID, domain.ImageKindPoster, catalogPoster)
	stored.SetGlobalLanguages(w.global)
	stored.SetLanguageOverride(w.arrival.ID, w.override)
	return w
}

func titleIDs(titles []domain.Title) []domain.TitleID {
	ids := make([]domain.TitleID, len(titles))
	for i, x := range titles {
		ids[i] = x.ID
	}
	return ids
}

func episodeIDs(episodes []domain.Episode) []domain.EpisodeID {
	ids := make([]domain.EpisodeID, len(episodes))
	for i, e := range episodes {
		ids[i] = e.ID
	}
	return ids
}

func TestCatalogFindsTitles(t *testing.T) {
	ctx, w := t.Context(), newCatalogWorld(t)

	got, err := w.repo.Title(ctx, w.duneNew.ID)
	if err != nil || got.External.Tmdb != w.duneNew.External.Tmdb || got.Year != w.duneNew.Year || !got.Released {
		t.Errorf("Title = %+v, %v; want %+v", got, err, w.duneNew)
	}
	got, err = w.repo.TitleByTmdb(ctx, domain.MediaKindMovie, w.duneNew.External.Tmdb)
	if err != nil || got.ID != w.duneNew.ID {
		t.Errorf("TitleByTmdb = %s, %v; want %s", got.ID, err, w.duneNew.ID)
	}
	if _, err := w.repo.TitleByTmdb(ctx, domain.MediaKindSeries, w.duneNew.External.Tmdb); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("TitleByTmdb of the other kind: %v, want ErrNotFound", err)
	}

	movie, yes, no := domain.MediaKindMovie, true, false
	for _, tc := range []struct {
		name   string
		filter domain.TitleFilter
		want   []domain.Title
	}{
		{"all, by name and then by year", domain.TitleFilter{}, []domain.Title{w.arrival, w.duneOld, w.duneNew, w.unseen, w.severance}},
		{"kind", domain.TitleFilter{Kind: &movie}, []domain.Title{w.arrival, w.duneOld, w.duneNew}},
		{"monitored", domain.TitleFilter{Monitored: &yes}, []domain.Title{w.arrival, w.duneNew, w.severance}},
		{"unreleased", domain.TitleFilter{Released: &no}, []domain.Title{w.arrival, w.duneOld}},
		{"ids", domain.TitleFilter{IDs: []domain.TitleID{w.severance.ID, w.duneOld.ID}}, []domain.Title{w.duneOld, w.severance}},
		{"combined", domain.TitleFilter{Kind: &movie, Monitored: &yes, Released: &yes}, []domain.Title{w.duneNew}},
	} {
		if got, err := w.repo.Titles(ctx, tc.filter); err != nil || !slices.Equal(titleIDs(got), titleIDs(tc.want)) {
			t.Errorf("%s: titles = %v, %v; want %v", tc.name, titleIDs(got), err, titleIDs(tc.want))
		}
	}
}

func TestCatalogFindsEpisodesInTheCurrentNumbering(t *testing.T) {
	ctx, w := t.Context(), newCatalogWorld(t)

	episodes, err := w.repo.Episodes(ctx, w.severance.ID)
	if want := episodeIDs([]domain.Episode{w.s1e1, w.s1e2, w.s2e1, w.s2e2}); err != nil || !slices.Equal(episodeIDs(episodes), want) {
		t.Errorf("Episodes = %v, %v; want %v", episodeIDs(episodes), err, want)
	}
	if episodes, err := w.repo.Episodes(ctx, w.duneNew.ID); err != nil || len(episodes) != 0 {
		t.Errorf("Episodes of a movie = %v, %v; want none", episodes, err)
	}
	got, err := w.repo.Episode(ctx, w.s2e1.ID)
	if err != nil || got.AiredSeason != w.s2e1.AiredSeason || got.AiredNumber != w.s2e1.AiredNumber {
		t.Errorf("Episode = %+v, %v; want %+v", got, err, w.s2e1)
	}
	if _, err := w.repo.Episode(ctx, domain.NewID[domain.EpisodeID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown episode: %v, want ErrNotFound", err)
	}
	got, err = w.repo.EpisodeByNumber(ctx, w.severance.ID, w.s2e1.Season, w.s2e1.Number)
	if err != nil || got.ID != w.s2e1.ID {
		t.Errorf("EpisodeByNumber = %s, %v; want %s", got.ID, err, w.s2e1.ID)
	}
	if _, err := w.repo.EpisodeByNumber(ctx, w.severance.ID, w.s2e1.AiredSeason, w.s2e1.AiredNumber); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("EpisodeByNumber with the aired number: %v, want ErrNotFound", err)
	}
}

func TestCatalogWantsWhatIsMonitoredAndReleased(t *testing.T) {
	ctx, w := t.Context(), newCatalogWorld(t)

	for _, tc := range []struct {
		title    domain.Title
		wanted   bool
		episodes []domain.Episode
	}{
		{w.severance, true, []domain.Episode{w.s1e1, w.s2e1}},
		{w.unseen, false, nil},
		{w.duneNew, true, nil},
		{w.arrival, false, nil},
		{w.duneOld, false, nil},
	} {
		got, wanted, err := w.repo.Wanted(ctx, tc.title.ID)
		if err != nil || wanted != tc.wanted || !slices.Equal(episodeIDs(got), episodeIDs(tc.episodes)) {
			t.Errorf("Wanted(%s, %d) = %v, %v, %v; want %v, %v", tc.title.Name, tc.title.Year, episodeIDs(got), wanted, err, episodeIDs(tc.episodes), tc.wanted)
		}
	}

	all := []domain.WantedScope{{Title: w.severance.ID}, {Title: w.unseen.ID}, {Title: w.duneNew.ID}, {Title: domain.NewID[domain.TitleID]()}}
	for _, tc := range []struct {
		name   string
		scopes []domain.WantedScope
		want   map[domain.TitleID][]domain.EpisodeID
	}{
		{"known titles", all, map[domain.TitleID][]domain.EpisodeID{w.severance.ID: {w.s1e1.ID, w.s2e1.ID}, w.unseen.ID: {}, w.duneNew.ID: {}}},
		{"one season", []domain.WantedScope{{Title: w.severance.ID, Seasons: []int{2}}}, map[domain.TitleID][]domain.EpisodeID{w.severance.ID: {w.s2e1.ID}}},
	} {
		if got, err := w.repo.WantedEpisodeIDs(ctx, tc.scopes); err != nil || !maps.EqualFunc(got, tc.want, slices.Equal[[]domain.EpisodeID]) {
			t.Errorf("%s: WantedEpisodeIDs = %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}

func TestCatalogImagesAndLanguages(t *testing.T) {
	ctx, w := t.Context(), newCatalogWorld(t)

	if got, err := w.repo.ImagePath(ctx, w.duneNew.ID, domain.ImageKindPoster); err != nil || got != catalogPoster {
		t.Errorf("ImagePath = %q, %v; want %q", got, err, catalogPoster)
	}
	if _, err := w.repo.ImagePath(ctx, w.duneNew.ID, domain.ImageKindLogo); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("image that is not in the cache: %v, want ErrNotFound", err)
	}
	if got, err := w.repo.WantedLanguages(ctx, w.arrival.ID); err != nil || !slices.Equal(got, w.override) {
		t.Errorf("WantedLanguages = %+v, %v; want the override %+v", got, err, w.override)
	}
	if got, err := w.repo.WantedLanguages(ctx, w.duneNew.ID); err != nil || !slices.Equal(got, w.global) {
		t.Errorf("WantedLanguages = %+v, %v; want the global list %+v", got, err, w.global)
	}
	if got, err := w.repo.GlobalLanguages(ctx); err != nil || !slices.Equal(got, w.global) {
		t.Errorf("GlobalLanguages = %+v, %v; want %+v", got, err, w.global)
	}
}

// Seed catalog #13.
func TestCatalogDoesNotFindAnUnknownTitle(t *testing.T) {
	ctx, w := t.Context(), newCatalogWorld(t)
	unknown := domain.NewID[domain.TitleID]()
	for name, read := range map[string]func() error{
		"Title":           func() error { _, err := w.repo.Title(ctx, unknown); return err },
		"Episodes":        func() error { _, err := w.repo.Episodes(ctx, unknown); return err },
		"Wanted":          func() error { _, _, err := w.repo.Wanted(ctx, unknown); return err },
		"WantedLanguages": func() error { _, err := w.repo.WantedLanguages(ctx, unknown); return err },
	} {
		if err := read(); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", name, err)
		}
	}
}
