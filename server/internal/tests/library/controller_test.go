package library_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/gussettest"
)

const (
	batchMoviesRoot = "/media/movies"
	batchFileSize   = 1000
	// tooManyTitles is one over the batch limit.
	tooManyTitles = 501
)

func batchFile(title domain.TitleID, transcoded bool, episodes ...domain.EpisodeRef) domain.MediaFile {
	id := domain.NewID[domain.MediaFileID]()
	return domain.MediaFile{
		ID: id, Title: title, Episodes: append([]domain.EpisodeRef{}, episodes...), RootFolder: batchMoviesRoot,
		Path: batchMoviesRoot + "/" + string(id) + ".mkv", Size: batchFileSize, Origin: domain.OriginDownload,
		Transcoded: transcoded, ImportedAt: time.Now().UTC(),
	}
}

func getJSON[T any](t *testing.T, client *gussettest.Client, path string, wantStatus int) T {
	t.Helper()
	rec := client.Do(http.MethodGet, path, nil)
	if rec.Code != wantStatus {
		t.Fatalf("GET %s = %d %s, want %d", path, rec.Code, rec.Body, wantStatus)
	}
	var body T
	if wantStatus == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
	}
	return body
}

func TestBatchFilesListsTitlesInOrderAndFiltersOnTranscoded(t *testing.T) {
	first, second := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	plain, done := batchFile(first, false), batchFile(second, true)
	f := newImportFixture(t, oneDevice)
	f.library.Put(plain, "")
	f.library.Put(done, "")
	h := f.as(true)

	all := getJSON[[]dtos.MediaFileResponse](t, h, fmt.Sprintf("/api/library/files?titles=%s&titles=%s", second, first), http.StatusOK)
	if len(all) != 2 || all[0].ID != done.ID || all[1].ID != plain.ID {
		t.Errorf("files = %+v, want the second title's file then the first's", all)
	}
	pending := getJSON[[]dtos.MediaFileResponse](t, h, fmt.Sprintf("/api/library/files?titles=%s&titles=%s&transcoded=false", first, second), http.StatusOK)
	if len(pending) != 1 || pending[0].ID != plain.ID {
		t.Errorf("not transcoded = %+v, want only the plain file", pending)
	}
}

func TestBatchFilesNeedsExactlyOneTitleSelector(t *testing.T) {
	h := newImportFixture(t, oneDevice).as(true)
	title := domain.NewID[domain.TitleID]()
	getJSON[any](t, h, "/api/library/files", http.StatusUnprocessableEntity)
	getJSON[any](t, h, fmt.Sprintf("/api/library/files?title=%s&titles=%s", title, title), http.StatusUnprocessableEntity)
	getJSON[any](t, h, fmt.Sprintf("/api/library/files?titles=%s&transcoded=maybe", title), http.StatusUnprocessableEntity)

	tooMany := strings.Repeat("titles=x&", tooManyTitles)
	getJSON[any](t, h, "/api/library/files?"+tooMany, http.StatusUnprocessableEntity)
	getJSON[any](t, h, "/api/library/coverage?"+tooMany, http.StatusUnprocessableEntity)
}

// coverageSeries stores a monitored series whose episodes are wanted unless listed in unwanted.
func coverageSeries(catalog *seeds.Catalog, tmdb domain.TmdbID, episodes int, unwanted ...int) (domain.TitleID, []domain.EpisodeRef) {
	series := domain.NewID[domain.TitleID]()
	catalog.PutTitle(domain.Title{ID: series, Kind: domain.MediaKindSeries, External: domain.ExternalIDs{Tmdb: tmdb}, Monitored: true, Released: true})
	refs := make([]domain.EpisodeRef, 0, episodes)
	for number := 1; number <= episodes; number++ {
		ref := domain.EpisodeRef{Episode: domain.NewID[domain.EpisodeID](), Season: 1, Number: number}
		catalog.PutEpisode(domain.Episode{
			ID: ref.Episode, Title: series, Season: 1, Number: number,
			Monitored: !slices.Contains(unwanted, number), Released: true,
		})
		refs = append(refs, ref)
	}
	return series, refs
}

// LB03: a file for an unwanted episode must not hide a missing wanted episode.
func TestCoverageCountsOnlyFilesOfWantedEpisodes(t *testing.T) {
	const wantedEpisodes, special = 4, 5
	f := newImportFixture(t, oneDevice)
	series, refs := coverageSeries(f.catalog, 1, special, special)
	for _, number := range []int{1, 2, 3, special} {
		f.library.Put(batchFile(series, false, refs[number-1]), "")
	}

	coverage := getJSON[[]dtos.TitleCoverageResponse](t, f.as(true), "/api/library/coverage?titles="+string(series), http.StatusOK)
	if len(coverage) != 1 || coverage[0].EpisodesWithFile != wantedEpisodes-1 || coverage[0].EpisodesWanted != wantedEpisodes {
		t.Errorf("coverage = %+v, want 3 of 4 wanted episodes with a file", coverage)
	}
}

func TestCoverageSortsByMissingEpisodes(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	complete, refs := coverageSeries(f.catalog, 1, 1)
	missing, _ := coverageSeries(f.catalog, 2, 3)
	f.library.Put(batchFile(complete, false, refs[0]), "")
	h := f.as(true)
	query := fmt.Sprintf("/api/library/coverage?titles=%s&titles=%s", complete, missing)

	coverage := getJSON[[]dtos.TitleCoverageResponse](t, h, query+"&sort=MISSING", http.StatusOK)
	if len(coverage) != 2 || coverage[0].Title != missing || coverage[1].Title != complete {
		t.Errorf("coverage = %+v, want the series with the most missing episodes first", coverage)
	}
	getJSON[any](t, h, query+"&sort=SIZE", http.StatusUnprocessableEntity)
}

func TestCoverageCountsEpisodesPerTitleForAdminsOnly(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	series, refs := coverageSeries(f.catalog, 1, 1)
	empty := domain.NewID[domain.TitleID]()
	f.library.Put(batchFile(series, false, refs[0]), "")

	coverage := getJSON[[]dtos.TitleCoverageResponse](t, f.as(true),
		fmt.Sprintf("/api/library/coverage?titles=%s&titles=%s", series, empty), http.StatusOK)
	want := []dtos.TitleCoverageResponse{{Title: series, EpisodesWithFile: 1, EpisodesWanted: 1, SizeBytes: batchFileSize}, {Title: empty}}
	if len(coverage) != len(want) || coverage[0] != want[0] || coverage[1] != want[1] {
		t.Errorf("coverage = %+v, want %+v", coverage, want)
	}
	getJSON[any](t, f.as(false), "/api/library/coverage?titles="+string(series), http.StatusForbidden)
}
