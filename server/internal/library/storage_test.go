package library_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/library"
	"magpie/internal/library/api"
	"magpie/internal/library/api/contracttest"
	"magpie/internal/library/fakes"
	"magpie/internal/platform/config"
	"magpie/internal/platform/httpserver"
)

const (
	gib        = int64(1) << 30
	day        = 24 * time.Hour
	viewerA    = "jellyfin-user-a"
	viewerB    = "jellyfin-user-b"
	moviePath  = "/data/media/movies/Dune (2021)/Dune (2021).mkv"
	otherPath  = "/jellyfin/movies/Dune (2021)/Dune (2021).mkv"
	seasonPath = "/data/media/tv/Show (2020)/Season %02d/Show S%02dE%02d.mkv"
)

var storageNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func newStorageFixture(t *testing.T) *importFixture {
	t.Helper()
	f := newImportFixture(t, oneDevice)
	library.SetClock(f.service, func() time.Time { return storageNow })
	return f
}

func (f *importFixture) seedStored(t *testing.T, file api.MediaFile) api.MediaFile {
	t.Helper()
	if file.ID == "" {
		file.ID = domain.NewID[domain.MediaFileID]()
	}
	file.Quality, file.Origin = quality, domain.OriginDownload
	if file.Episodes == nil {
		file.Episodes = []domain.EpisodeRef{}
	}
	if err := library.SeedFiles(context.Background(), f.db, []contracttest.StoredFile{{File: file, ETag: "etag"}}); err != nil {
		t.Fatal(err)
	}
	return file
}

func (f *importFixture) seedMovie(t *testing.T, size int64, runtime time.Duration, age time.Duration) api.MediaFile {
	t.Helper()
	return f.seedStored(t, api.MediaFile{
		Title: f.movie.ID, RootFolder: f.layout.movies, Path: moviePath, Size: size,
		MediaInfo: api.MediaInfo{Duration: runtime}, ImportedAt: storageNow.Add(-age),
	})
}

func (f *importFixture) seedEpisode(t *testing.T, season, number int, age time.Duration) api.MediaFile {
	t.Helper()
	ref := domain.EpisodeRef{Episode: domain.NewID[domain.EpisodeID](), Season: season, Number: number}
	if season == 1 {
		ref.Episode = f.episodes[number-1].ID
	}
	return f.seedStored(t, api.MediaFile{
		Title: f.show.ID, RootFolder: f.layout.tv, Path: episodePath(season, number), Size: gib,
		MediaInfo: api.MediaInfo{Duration: fullRuntime}, Episodes: []domain.EpisodeRef{ref},
		ImportedAt: storageNow.Add(-age),
	})
}

func episodePath(season, number int) string {
	return fmt.Sprintf(seasonPath, season, season, number)
}

func (f *importFixture) serveStorage(admin bool) http.Handler {
	controllers := []httpserver.Controller{library.NewStorageController(f.service)}
	mux := httpserver.Build(config.Env{}, httpserver.ModeServe, controllers).Mux
	principal := domain.Principal{User: domain.NewID[domain.UserID](), Admin: admin}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(domain.WithPrincipal(r.Context(), principal)))
	})
}

func played(path, user string, ago time.Duration) library.PlayRecord {
	at := storageNow.Add(-ago)
	return library.PlayRecord{Path: path, User: user, Played: true, PlayCount: 1, LastPlayedAt: &at}
}

func (f *importFixture) syncPlays(t *testing.T, plays ...library.PlayRecord) {
	t.Helper()
	f.jellyfin.SetPlays(plays)
	if err := f.service.SyncWatchHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f *importFixture) storage(t *testing.T) library.StorageOverview {
	t.Helper()
	o, err := f.service.Storage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func titleIn(t *testing.T, o library.StorageOverview, id domain.TitleID) library.StorageTitle {
	t.Helper()
	i := slices.IndexFunc(o.Titles, func(s library.StorageTitle) bool { return s.Title == id })
	if i < 0 {
		t.Fatalf("title %s is not listed in %+v", id, o.Titles)
	}
	return o.Titles[i]
}

func TestAMovieNobodyStartedIsSuggestedOnceItIsOld(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 100*day)
	f.syncPlays(t)

	got := titleIn(t, f.storage(t), f.movie.ID)
	if !slices.Equal(got.Reasons, []library.SuggestionReason{library.ReasonNeverWatched}) {
		t.Errorf("reasons = %v, want NEVER_WATCHED", got.Reasons)
	}
	if got.Watch.Started {
		t.Errorf("watch = %+v, want not started", got.Watch)
	}
}

func TestARecentlyImportedMovieIsNotSuggested(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 10*day)
	f.syncPlays(t)

	if got := titleIn(t, f.storage(t), f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none", got.Reasons)
	}
}

func TestWatchSuggestionsWaitForTheFirstSync(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 100*day)

	o := f.storage(t)
	if o.Sync.Trusted() {
		t.Error("an unsynced history is trusted")
	}
	if got := titleIn(t, o, f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none before a sync", got.Reasons)
	}
}

func TestAHistoryThatMatchesNoFileTurnsWatchSuggestionsOff(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 100*day)
	f.syncPlays(t, played(otherPath, viewerA, day))

	o := f.storage(t)
	if o.Sync.Trusted() || o.Sync.PlayedPaths != 1 || o.Sync.MatchedPaths != 0 {
		t.Errorf("sync = %+v, want one played path, none matched, untrusted", o.Sync)
	}
	if got := titleIn(t, o, f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none while paths don't match", got.Reasons)
	}
}

func TestAMovieNotPlayedForMonthsIsStale(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 400*day)
	f.syncPlays(t, played(moviePath, viewerA, 200*day), played(moviePath, viewerB, 190*day))

	got := titleIn(t, f.storage(t), f.movie.ID)
	if !slices.Equal(got.Reasons, []library.SuggestionReason{library.ReasonStale}) {
		t.Errorf("reasons = %v, want STALE", got.Reasons)
	}
	if got.Watch.Viewers != 2 || got.Watch.Plays != 2 || !got.Watch.LastPlayedAt.Equal(storageNow.Add(-190*day)) {
		t.Errorf("watch = %+v, want 2 viewers, 2 plays, last 190 days ago", got.Watch)
	}
}

func TestAMoviePlayedLatelyIsNotSuggested(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 400*day)
	f.syncPlays(t, played(moviePath, viewerA, 200*day), played(moviePath, viewerB, 3*day))

	if got := titleIn(t, f.storage(t), f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none", got.Reasons)
	}
}

func TestAMovieMarkedWatchedWithoutADateIsNotStale(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 5*day)
	f.syncPlays(t, library.PlayRecord{Path: moviePath, User: viewerA, Played: true})

	if got := titleIn(t, f.storage(t), f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none without a play date", got.Reasons)
	}
}

func TestOneUndatedViewerKeepsAMovieFromGoingStale(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 400*day)
	f.syncPlays(t, played(moviePath, viewerA, 200*day), library.PlayRecord{Path: moviePath, User: viewerB, Played: true})

	if got := titleIn(t, f.storage(t), f.movie.ID); len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none while one viewer's play has no date", got.Reasons)
	}
}

func TestAnUndatedDuplicateItemKeepsAMovieFromGoingStale(t *testing.T) {
	undated := library.PlayRecord{Path: moviePath, User: viewerA, Played: true}
	dated := played(moviePath, viewerA, 200*day)
	for name, plays := range map[string][]library.PlayRecord{
		"dated first":   {dated, undated},
		"undated first": {undated, dated},
	} {
		t.Run(name, func(t *testing.T) {
			f := newStorageFixture(t)
			f.seedMovie(t, 4*gib, 2*time.Hour, 400*day)
			f.syncPlays(t, plays...)

			if got := titleIn(t, f.storage(t), f.movie.ID); len(got.Reasons) != 0 {
				t.Errorf("reasons = %v, want none while one of the user's plays has no date", got.Reasons)
			}
		})
	}
}

func TestAnUndatedEpisodeKeepsItsSeasonFromFinishing(t *testing.T) {
	f := newStorageFixture(t)
	first := f.seedEpisode(t, 1, 1, 300*day)
	second := f.seedEpisode(t, 1, 2, 300*day)
	f.syncPlays(t, played(first.Path, viewerA, 70*day), library.PlayRecord{Path: second.Path, User: viewerA, Played: true})

	if got := titleIn(t, f.storage(t), f.show.ID).Seasons[0]; len(got.Reasons) != 0 {
		t.Errorf("reasons = %v, want none while an episode's play has no date", got.Reasons)
	}
}

func TestAnEmptyLibraryListsNoTitles(t *testing.T) {
	f := newStorageFixture(t)
	f.syncPlays(t)

	if got := f.storage(t).Titles; len(got) != 0 {
		t.Errorf("titles = %+v, want none while no title has a file", got)
	}
}

func TestASyncThatIsRunningShowsAndBlocksAnother(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, day)
	ctx := context.Background()
	f.jellyfin.DelayMethod(fakes.JellyfinLibraryPlayHistory, 200*time.Millisecond)
	done := make(chan error, 1)
	go func() { done <- f.service.SyncWatchHistory(ctx) }()
	<-f.jellyfin.Entered(fakes.JellyfinLibraryPlayHistory)

	if !f.storage(t).Sync.Running {
		t.Error("a scheduled sync in progress isn't shown as running")
	}
	if _, err := f.service.StartWatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.queue.drain(); len(got) != 0 {
		t.Errorf("queued %v while a sync runs, want nothing", got)
	}
	if err := f.service.SyncWatchHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := f.jellyfin.Called(fakes.JellyfinLibraryPlayHistory); got != 1 {
		t.Errorf("Jellyfin was read %d times, want once", got)
	}
	if f.storage(t).Sync.Running {
		t.Error("the sync is still shown as running after it finished")
	}
}

func TestAMovieOverTheSizePerHourIsLarge(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 30*gib, time.Hour, 10*day)

	if got := titleIn(t, f.storage(t), f.movie.ID); !slices.Equal(got.Reasons, []library.SuggestionReason{library.ReasonLarge}) {
		t.Errorf("reasons = %v, want LARGE", got.Reasons)
	}
}

func TestASeasonEveryoneFinishedIsSuggestedBySeason(t *testing.T) {
	f := newStorageFixture(t)
	first := f.seedEpisode(t, 1, 1, 300*day)
	second := f.seedEpisode(t, 1, 2, 300*day)
	f.seedEpisode(t, 2, 1, 5*day)
	f.syncPlays(t, played(first.Path, viewerA, 70*day), played(second.Path, viewerB, 65*day))

	show := titleIn(t, f.storage(t), f.show.ID)
	if len(show.Seasons) != 2 {
		t.Fatalf("seasons = %+v, want 2", show.Seasons)
	}
	s1, s2 := show.Seasons[0], show.Seasons[1]
	if *s1.Season != 1 || s1.Episodes != 2 || s1.EpisodesWatched != 2 || s1.Watch.Viewers != 2 {
		t.Errorf("season 1 = %+v, want 2 of 2 watched by 2 viewers", s1)
	}
	if !slices.Equal(s1.Reasons, []library.SuggestionReason{library.ReasonFinishedSeason}) {
		t.Errorf("season 1 reasons = %v, want FINISHED_SEASON", s1.Reasons)
	}
	if len(s2.Reasons) != 0 {
		t.Errorf("season 2 reasons = %v, want none", s2.Reasons)
	}
	if len(show.Reasons) != 0 || show.Size != 3*gib || len(show.Files) != 3 {
		t.Errorf("series totals = %+v, want 3 GiB in 3 files with no reasons of their own", show.StorageGroup)
	}
}

func TestAHalfWatchedSeasonIsNotFinished(t *testing.T) {
	f := newStorageFixture(t)
	first := f.seedEpisode(t, 1, 1, 300*day)
	f.seedEpisode(t, 1, 2, 300*day)
	f.syncPlays(t, played(first.Path, viewerA, 70*day))

	if got := titleIn(t, f.storage(t), f.show.ID).Seasons[0]; slices.Contains(got.Reasons, library.ReasonFinishedSeason) {
		t.Errorf("reasons = %v, want no FINISHED_SEASON", got.Reasons)
	}
}

func TestKeepingAWholeSeriesKeepsEverySeason(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)
	f.seedEpisode(t, 2, 1, 300*day)
	ctx := context.Background()
	whole := domain.StorageScope{Title: f.show.ID, WholeSeries: true}
	if err := f.service.SetKept(ctx, whole, true); err != nil {
		t.Fatal(err)
	}

	show := titleIn(t, f.storage(t), f.show.ID)
	if !show.Kept || !show.Seasons[0].Kept || !show.Seasons[1].Kept {
		t.Errorf("kept = %v / %v / %v, want the series and both seasons kept", show.Kept, show.Seasons[0].Kept, show.Seasons[1].Kept)
	}

	if err := f.service.SetKept(ctx, whole, false); err != nil {
		t.Fatal(err)
	}
	if show := titleIn(t, f.storage(t), f.show.ID); show.Kept || show.Seasons[0].Kept {
		t.Error("the series is still kept after showing it again")
	}
}

func TestKeepingOneSeasonLeavesTheOthers(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)
	f.seedEpisode(t, 2, 1, 300*day)
	if err := f.service.SetKept(context.Background(), domain.StorageScope{Title: f.show.ID, Seasons: []int{2}}, true); err != nil {
		t.Fatal(err)
	}

	show := titleIn(t, f.storage(t), f.show.ID)
	if show.Kept || show.Seasons[0].Kept || !show.Seasons[1].Kept {
		t.Errorf("kept = %v / %v / %v, want only season 2", show.Kept, show.Seasons[0].Kept, show.Seasons[1].Kept)
	}
}

func TestShowingOneSeasonAgainKeepsTheOtherSeasons(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)
	f.seedEpisode(t, 2, 1, 300*day)
	ctx := context.Background()
	if err := f.service.SetKept(ctx, domain.StorageScope{Title: f.show.ID, WholeSeries: true}, true); err != nil {
		t.Fatal(err)
	}

	if err := f.service.SetKept(ctx, domain.StorageScope{Title: f.show.ID, Seasons: []int{1}}, false); err != nil {
		t.Fatal(err)
	}

	show := titleIn(t, f.storage(t), f.show.ID)
	if show.Kept || show.Seasons[0].Kept || !show.Seasons[1].Kept {
		t.Errorf("kept = %v / %v / %v, want only season 2 kept", show.Kept, show.Seasons[0].Kept, show.Seasons[1].Kept)
	}
}

func TestKeepRejectsAnEmptySeriesScope(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)

	err := f.service.SetKept(context.Background(), domain.StorageScope{Title: f.show.ID}, true)
	if !errors.Is(err, domain.ErrInvalidScope) {
		t.Fatalf("SetKept = %v, want ErrInvalidScope", err)
	}
	if titleIn(t, f.storage(t), f.show.ID).Kept {
		t.Error("an empty scope kept the whole series")
	}
}

func TestKeepAMovie(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 100*day)

	if err := f.service.SetKept(context.Background(), domain.StorageScope{Title: f.movie.ID}, true); err != nil {
		t.Fatal(err)
	}
	if !titleIn(t, f.storage(t), f.movie.ID).Kept {
		t.Error("the movie is not kept")
	}
}

func TestRootFoldersOnOneDiskShareItsUsage(t *testing.T) {
	f := newStorageFixture(t)
	f.disks.Set(f.layout.movies, library.DiskUsage{Total: 100 * gib, Free: 40 * gib})
	f.seedMovie(t, 4*gib, 2*time.Hour, day)
	f.seedEpisode(t, 1, 1, day)

	o := f.storage(t)
	if len(o.Disks) != 1 {
		t.Fatalf("disks = %+v, want one shared by both root folders", o.Disks)
	}
	d := o.Disks[0]
	if !slices.Equal(d.Paths, []string{f.layout.movies, f.layout.tv}) || d.Magpie != 5*gib || d.Usage.Free != 40*gib {
		t.Errorf("disk = %+v, want both roots, 5 GiB of Magpie files, 40 GiB free", d)
	}
}

func TestADiskThatCantBeReadSaysWhy(t *testing.T) {
	f := newStorageFixture(t)

	o := f.storage(t)
	if len(o.Disks) != 1 || o.Disks[0].Error == "" {
		t.Errorf("disks = %+v, want one with an error", o.Disks)
	}
}

func TestAFailedSyncKeepsTheLastHistory(t *testing.T) {
	f := newStorageFixture(t)
	f.seedMovie(t, 4*gib, 2*time.Hour, 400*day)
	f.syncPlays(t, played(moviePath, viewerA, 200*day))
	f.jellyfin.FailNext(fakes.JellyfinLibraryPlayHistory, library.ErrJellyfinUnavailable)
	if err := f.service.SyncWatchHistory(context.Background()); err != nil {
		t.Fatal(err)
	}

	o := f.storage(t)
	if o.Sync.Error == "" || o.Sync.SyncedAt == nil {
		t.Errorf("sync = %+v, want the error and the last successful sync", o.Sync)
	}
	if got := titleIn(t, o, f.movie.ID); !got.Watch.Started {
		t.Error("the failed sync dropped the history")
	}
}

func TestStartingASyncWhileOneRunsQueuesNothingMore(t *testing.T) {
	f := newStorageFixture(t)
	ctx := context.Background()
	for range 2 {
		if _, err := f.service.StartWatchSync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.queue.drain(); len(got) != 1 {
		t.Errorf("queued %v, want one task", got)
	}
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func put(h http.Handler, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func TestKeepWithAnEmptySeriesScopeIsABadRequest(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)
	body := `{"scope":{"titleId":"` + string(f.show.ID) + `","seasons":[]},"kept":true}`

	if rec := put(f.serveStorage(true), "/api/library/storage/keep", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("keep = %d %s, want 400", rec.Code, rec.Body)
	}
}

func TestKeepOneSeasonOverHTTP(t *testing.T) {
	f := newStorageFixture(t)
	f.seedEpisode(t, 1, 1, 300*day)
	f.seedEpisode(t, 2, 1, 300*day)
	body := `{"scope":{"titleId":"` + string(f.show.ID) + `","seasons":[2]},"kept":true}`

	if rec := put(f.serveStorage(true), "/api/library/storage/keep", body); rec.Code != http.StatusNoContent {
		t.Fatalf("keep = %d %s", rec.Code, rec.Body)
	}
	show := titleIn(t, f.storage(t), f.show.ID)
	if show.Seasons[0].Kept || !show.Seasons[1].Kept {
		t.Errorf("kept = %v / %v, want only season 2", show.Seasons[0].Kept, show.Seasons[1].Kept)
	}
}

func TestAnAdminDeletesSeveralFilesAtOnce(t *testing.T) {
	f := newStorageFixture(t)
	first := f.seedEpisodeFile(t, domain.EpisodeRef{Episode: f.episodes[0].ID, Season: 1, Number: 1})
	second := f.seedEpisodeFile(t, domain.EpisodeRef{Episode: f.episodes[1].ID, Season: 1, Number: 2})
	body := `{"files":["` + string(first.ID) + `","` + string(second.ID) + `"]}`

	if rec := post(f.serveStorage(false), "/api/library/storage/delete", body); rec.Code != http.StatusForbidden {
		t.Errorf("requester delete = %d, want 403", rec.Code)
	}
	if rec := post(f.serveStorage(true), "/api/library/storage/delete", body); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if f.files.Exists(first.Path) || f.files.Exists(second.Path) {
		t.Error("a file is still on disk")
	}
	if got := f.deleted(t); len(got) != 2 {
		t.Errorf("FileDeleted = %+v, want two", got)
	}
	if got := f.jellyfin.Refreshed(); len(got) != 1 {
		t.Errorf("refreshed %v, want the season folder once", got)
	}
}

func TestDeletingAnUnknownFileStopsWithNotFound(t *testing.T) {
	f := newStorageFixture(t)
	err := f.service.DeleteFiles(context.Background(), []domain.MediaFileID{domain.NewID[domain.MediaFileID]()})
	if !errors.Is(err, api.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
