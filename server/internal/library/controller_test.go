package library_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	catalogapi "magpie/internal/catalog/api"
	catalogtest "magpie/internal/catalog/api/contracttest"
	"magpie/internal/domain"
	"magpie/internal/library"
	"magpie/internal/library/api"
	"magpie/internal/library/api/contracttest"

	"github.com/bwees/gusset/gussettest"
)

const (
	batchMoviesRoot = "/media/movies"
	batchFileSize   = 1000
	// tooManyTitles is one over the batch limit.
	tooManyTitles = 501
)

func batchFile(title domain.TitleID, transcoded bool, episodes ...domain.EpisodeRef) contracttest.StoredFile {
	id := domain.NewID[domain.MediaFileID]()
	return contracttest.StoredFile{File: api.MediaFile{
		ID: id, Title: title, Episodes: append([]domain.EpisodeRef{}, episodes...), RootFolder: batchMoviesRoot,
		Path: batchMoviesRoot + "/" + string(id) + ".mkv", Size: batchFileSize, Origin: domain.OriginDownload,
		Transcoded: transcoded, ImportedAt: time.Now().UTC(),
	}}
}

func (f *importFixture) seedFiles(t *testing.T, files ...contracttest.StoredFile) {
	t.Helper()
	if err := library.SeedFiles(context.Background(), f.db, files); err != nil {
		t.Fatal(err)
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
	f.seedFiles(t, plain, done)
	h := f.as(true)

	all := getJSON[[]library.MediaFileResponse](t, h, fmt.Sprintf("/api/library/files?titles=%s&titles=%s", second, first), http.StatusOK)
	if len(all) != 2 || all[0].ID != done.File.ID || all[1].ID != plain.File.ID {
		t.Errorf("files = %+v, want the second title's file then the first's", all)
	}
	pending := getJSON[[]library.MediaFileResponse](t, h, fmt.Sprintf("/api/library/files?titles=%s&titles=%s&transcoded=false", first, second), http.StatusOK)
	if len(pending) != 1 || pending[0].ID != plain.File.ID {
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

// coverageSeries is a monitored series in the catalog fake whose episodes are wanted unless listed in unwanted.
func coverageSeries(catalog *catalogtest.Fake, episodes int, unwanted ...int) (domain.TitleID, []domain.EpisodeRef) {
	series := domain.NewID[domain.TitleID]()
	catalog.PutTitle(catalogapi.Title{ID: series, Kind: domain.MediaKindSeries, Monitored: true, Released: true})
	refs := make([]domain.EpisodeRef, 0, episodes)
	for number := 1; number <= episodes; number++ {
		ref := domain.EpisodeRef{Episode: domain.NewID[domain.EpisodeID](), Season: 1, Number: number}
		catalog.PutEpisode(catalogapi.Episode{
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
	series, refs := coverageSeries(f.catalog, special, special)
	f.seedFiles(t,
		batchFile(series, false, refs[0]), batchFile(series, false, refs[1]), batchFile(series, false, refs[2]),
		batchFile(series, false, refs[special-1]),
	)

	coverage := getJSON[[]library.TitleCoverageResponse](t, f.as(true), "/api/library/coverage?titles="+string(series), http.StatusOK)
	if len(coverage) != 1 || coverage[0].EpisodesWithFile != wantedEpisodes-1 || coverage[0].EpisodesWanted != wantedEpisodes {
		t.Errorf("coverage = %+v, want 3 of 4 wanted episodes with a file", coverage)
	}
}

func TestCoverageSortsByMissingEpisodes(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	complete, refs := coverageSeries(f.catalog, 1)
	missing, _ := coverageSeries(f.catalog, 3)
	f.seedFiles(t, batchFile(complete, false, refs[0]))
	h := f.as(true)
	query := fmt.Sprintf("/api/library/coverage?titles=%s&titles=%s", complete, missing)

	coverage := getJSON[[]library.TitleCoverageResponse](t, h, query+"&sort=MISSING", http.StatusOK)
	if len(coverage) != 2 || coverage[0].Title != missing || coverage[1].Title != complete {
		t.Errorf("coverage = %+v, want the series with the most missing episodes first", coverage)
	}
	getJSON[any](t, h, query+"&sort=SIZE", http.StatusUnprocessableEntity)
}

func TestCoverageCountsEpisodesPerTitleForAdminsOnly(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	series, refs := coverageSeries(f.catalog, 1)
	empty := domain.NewID[domain.TitleID]()
	f.seedFiles(t, batchFile(series, false, refs[0]))

	coverage := getJSON[[]library.TitleCoverageResponse](t, f.as(true),
		fmt.Sprintf("/api/library/coverage?titles=%s&titles=%s", series, empty), http.StatusOK)
	want := []library.TitleCoverageResponse{{Title: series, EpisodesWithFile: 1, EpisodesWanted: 1, SizeBytes: batchFileSize}, {Title: empty}}
	if len(coverage) != len(want) || coverage[0] != want[0] || coverage[1] != want[1] {
		t.Errorf("coverage = %+v, want %+v", coverage, want)
	}
	getJSON[any](t, f.as(false), "/api/library/coverage?titles="+string(series), http.StatusForbidden)
}
