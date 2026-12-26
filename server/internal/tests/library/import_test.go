package library_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
	"github.com/skudra-go/ant"
)

// importMovie imports Dune and returns its FileImported.
func (f *importFixture) importMovie(t *testing.T) events.FileImported {
	t.Helper()
	f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)
	f.app.Deliver(t, f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p.mkv"))
	imported := f.imported(t)
	if len(imported) != 1 {
		t.Fatalf("%d FileImported, want 1", len(imported))
	}
	return imported[0]
}

func (f *importFixture) available(t *testing.T) []events.ItemAvailable {
	t.Helper()
	return f.app.Events[events.ItemAvailable]()
}

const (
	downloadsDevice uint64 = 2
	mediaDevice     uint64 = 3
	// remountedDevice is mediaDevice's share mounted again, as on another node.
	remountedDevice uint64 = 4

	duneTmdb     domain.TmdbID = 438631
	showTmdb     domain.TmdbID = 1399
	movieMinutes               = 155
	showMinutes                = 50
	showEpisodes               = 10

	movieRelease = "Dune.2021.1080p.WEB-DL.DDP5.1.H.264-FLUX"
	packRelease  = "Show.2020.S01.1080p.WEB-DL.DDP5.1.H.264-GRP"
	infoHash     = "3a929e0159bfe761ca2f4b0b3b8dfe0de806c9d9"

	// longestRetry is the longest wait before a retry of an import.
	longestRetry = 10 * time.Minute

	sampleRuntime = 40 * time.Second
	fullRuntime   = 45 * time.Minute
)

var quality = domain.Quality{ID: 3, Name: "WEBDL-1080p", Source: "WEB", Resolution: 1080}

// layout is where downloads and the library live: one device for both, or one each.
type layout struct {
	downloads, movies, tv string
}

var (
	oneDevice  = layout{downloads: "/data/downloads", movies: "/data/media/movies", tv: "/data/media/tv"}
	twoDevices = layout{downloads: "/downloads", movies: "/media/movies", tv: "/media/tv"}
)

type importFixture struct {
	app       *apptest.App
	db        *database.DB
	files     *fakes.FileSystem
	prober    *fakes.MediaProber
	hasher    *fakes.Hasher
	jellyfin  *fakes.JellyfinLibrary
	disks     *fakes.DiskSpace
	downloads *fakes.DownloadLocation
	catalog   *seeds.Catalog
	library   *seeds.Library
	service   *services.LibraryService
	repo      *repositories.LibraryRepository
	layout    layout
	movie     domain.Title
	show      domain.Title
	// episodes are the show's season 1, in order.
	episodes []domain.Episode
}

func newImportFixture(t *testing.T, l layout, extra ...any) *importFixture {
	t.Helper()
	ctx := context.Background()
	files := fakes.NewFileSystem()
	if l == oneDevice {
		files.Mount("/data", mediaDevice)
	} else {
		files.Mount("/downloads", downloadsDevice)
		files.Mount("/media", mediaDevice)
	}
	for _, dir := range []string{l.downloads, l.movies, l.tv} {
		if err := files.MkdirAll(dir); err != nil {
			t.Fatal(err)
		}
	}

	movie := domain.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindMovie, Name: "Dune", Year: 2021,
		External: domain.ExternalIDs{Tmdb: duneTmdb}, RuntimeMinutes: movieMinutes,
	}
	show := domain.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindSeries, Name: "Show", Year: 2020,
		External: domain.ExternalIDs{Tmdb: showTmdb}, RuntimeMinutes: showMinutes,
	}
	var episodes []domain.Episode
	for n := 1; n <= showEpisodes; n++ {
		episodes = append(episodes, domain.Episode{
			ID: domain.NewID[domain.EpisodeID](), Title: show.ID, Season: 1, Number: n,
			AiredSeason: 1, AiredNumber: n, RuntimeMinutes: showMinutes, Monitored: true, Released: true,
		})
	}

	f := &importFixture{
		files: files, prober: fakes.NewMediaProber(), hasher: fakes.NewHasher(files), jellyfin: fakes.NewJellyfinLibrary(),
		downloads: fakes.NewDownloadLocation(), disks: fakes.NewDiskSpace(),
		layout: l, movie: movie, show: show, episodes: episodes,
	}
	f.app = apptest.New(t, append(extra,
		services.NewLibraryService, controllers.NewLibraryController, controllers.NewScanController, controllers.NewStorageController,
		apptest.Value(providers.NewFileGate(nil)),
		apptest.Value(files), apptest.Value(f.prober), apptest.Value(f.hasher), apptest.Value(f.jellyfin),
		apptest.Value(f.downloads), apptest.Value(f.disks), fakes.NewTMDB,
	)...)
	f.db, f.repo, f.service = f.app.DB(), f.app.Get[*repositories.LibraryRepository](), f.app.Get[*services.LibraryService]()
	f.catalog, f.library = seeds.NewCatalog(t, f.db), seeds.NewLibrary(t, f.db)
	f.catalog.PutTitle(movie)
	f.catalog.PutTitle(show)
	for _, e := range episodes {
		f.catalog.PutEpisode(e)
	}
	for kind, path := range map[domain.MediaKind]string{domain.MediaKindMovie: l.movies, domain.MediaKindSeries: l.tv} {
		if _, err := f.service.AddRootFolder(ctx, kind, path); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// download writes a video of the given runtime into the downloads folder.
func (f *importFixture) download(t *testing.T, rel string, runtime time.Duration) string {
	t.Helper()
	path := filepath.Join(f.layout.downloads, rel)
	if err := f.files.MkdirAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := f.files.WriteFile(path, []byte("content of "+rel)); err != nil {
		t.Fatal(err)
	}
	if runtime > 0 {
		f.prober.Set(path, domain.MediaInfo{Duration: domain.Duration(runtime), Container: "matroska"})
	}
	return path
}

func (f *importFixture) movieDownload(mode domain.SeedingMode, content string, files ...string) events.DownloadCompleted {
	return f.completed(f.movie.ID, nil, movieRelease, mode, content, files...)
}

func (f *importFixture) completed(title domain.TitleID, episodes []domain.EpisodeID, release string, mode domain.SeedingMode, content string, files ...string) events.DownloadCompleted {
	c := events.DownloadCompleted{
		Download: domain.NewID[domain.DownloadID](), Title: title, Episodes: episodes,
		ContentPath: filepath.Join(f.layout.downloads, content), ReleaseName: release, InfoHash: infoHash,
		Quality: quality, SeedingMode: mode, Files: []events.DownloadFile{},
	}
	for _, file := range files {
		c.Files = append(c.Files, events.DownloadFile{Path: file, Size: 1})
	}
	return c
}

// as is a client that is signed in as an admin, or as a user without permissions.
func (f *importFixture) as(admin bool) *gussettest.Client {
	return f.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: admin})
}

// retryImport starts the retry that a failed import booked.
func (f *importFixture) retryImport() { f.app.Advance(longestRetry) }

func (f *importFixture) imported(t *testing.T) []events.FileImported {
	t.Helper()
	return f.app.Events[events.FileImported]()
}

func (f *importFixture) imp(t *testing.T, id domain.DownloadID) events.Import {
	t.Helper()
	imp, err := f.repo.Import(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

func (f *importFixture) moviePath() string {
	return filepath.Join(f.layout.movies, "Dune (2021) [tmdbid-438631]", "Dune (2021).mkv")
}

func (f *importFixture) stat(t *testing.T, path string) clients.FileInfo {
	t.Helper()
	info, err := f.files.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info
}

// Seed library #1.
func TestASeedingMovieOnOneDeviceIsHardlinked(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	source := f.download(t, "Dune.2021.1080p/Dune.2021.1080p.mkv", 2*time.Hour)
	c := f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p", "Dune.2021.1080p/Dune.2021.1080p.mkv")

	f.app.Deliver(t, c)

	if src, dst := f.stat(t, source), f.stat(t, f.moviePath()); src.Inode != dst.Inode {
		t.Errorf("library file inode %d, source %d: want a hardlink", dst.Inode, src.Inode)
	}
	if n := f.files.Called(fakes.FileSystemCopy); n != 0 {
		t.Errorf("Copy called %d times on one device", n)
	}
	imported := f.imported(t)
	if len(imported) != 1 {
		t.Fatalf("%d FileImported, want 1", len(imported))
	}
	wantHash, _ := f.hasher.OSHash(f.moviePath())
	got := imported[0]
	if got.OSHash == "" || got.OSHash != wantHash || got.ReleaseName != movieRelease || got.Path != f.moviePath() ||
		got.Origin != domain.OriginDownload || got.Download == nil || *got.Download != c.Download || len(got.Episodes) != 0 {
		t.Errorf("FileImported = %+v", got)
	}
	file, err := f.repo.File(context.Background(), got.MediaFile)
	if err != nil {
		t.Fatal(err)
	}
	if file.InfoHash != infoHash || file.OSHash != wantHash || file.ReleaseName != movieRelease || file.RootFolder != f.layout.movies {
		t.Errorf("stored file = %+v", file)
	}
	if imp := f.imp(t, c.Download); imp.Status != domain.LibraryImportImported {
		t.Errorf("import status = %s", imp.Status)
	}
}

// Seed library #2.
func TestASeedingMovieAcrossDevicesIsCopied(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	source := f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)

	f.app.Deliver(t, f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p.mkv"))

	src, dst := f.stat(t, source), f.stat(t, f.moviePath())
	if dst.Device != mediaDevice || src.Inode == dst.Inode {
		t.Errorf("library file %+v, source %+v: want a copy on the media device", dst, src)
	}
	if n := f.files.Called(fakes.FileSystemCopy); n != 1 {
		t.Errorf("Copy called %d times, want once", n)
	}
	if len(f.imported(t)) != 1 {
		t.Error("want one FileImported")
	}
}

// Seed library #3.
func TestADontSeedMovieIsMoved(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	source := f.download(t, "Dune.2021.1080p/Dune.2021.1080p.mkv", 2*time.Hour)

	f.app.Deliver(t, f.movieDownload(domain.DontSeed, "Dune.2021.1080p", "Dune.2021.1080p/Dune.2021.1080p.mkv"))

	if f.files.Exists(source) {
		t.Error("the source still exists after a move")
	}
	f.stat(t, f.moviePath())
	if len(f.imported(t)) != 1 {
		t.Error("want one FileImported")
	}
}

func (f *importFixture) packFiles(t *testing.T, folder string) []string {
	t.Helper()
	var rels []string
	for _, e := range f.episodes {
		rel := fmt.Sprintf("%s/Show.2020.S01E%02d.1080p.WEB-DL-GRP.mkv", folder, e.Number)
		f.download(t, rel, fullRuntime)
		rels = append(rels, rel)
	}
	return rels
}

func (f *importFixture) episodeIDs() []domain.EpisodeID {
	ids := make([]domain.EpisodeID, 0, len(f.episodes))
	for _, e := range f.episodes {
		ids = append(ids, e.ID)
	}
	return ids
}

// Seed library #4.
func TestASeasonPackImportsEachEpisodeAndSkipsTheSample(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	folder := "Show.2020.S01.1080p"
	rels := f.packFiles(t, folder)
	sample := folder + "/sample.mkv"
	f.download(t, sample, sampleRuntime)

	f.app.Deliver(t, f.completed(f.show.ID, f.episodeIDs(), packRelease, domain.SeedUntilGoals, folder, append(rels, sample)...))

	messages := f.imported(t)
	if len(messages) != showEpisodes {
		t.Fatalf("%d FileImported, want %d", len(messages), showEpisodes)
	}
	for _, e := range f.episodes {
		path := filepath.Join(f.layout.tv, "Show (2020) [tmdbid-1399]", "Season 01", fmt.Sprintf("Show S01E%02d.mkv", e.Number))
		f.stat(t, path)
		i := slices.IndexFunc(messages, func(ev events.FileImported) bool { return ev.Path == path })
		if i < 0 || len(messages[i].Episodes) != 1 || messages[i].Episodes[0].Episode != e.ID {
			t.Errorf("no FileImported for %s mapped to E%02d", path, e.Number)
		}
	}
	for _, ev := range messages {
		if filepath.Base(ev.Path) == "sample.mkv" {
			t.Error("the sample was imported")
		}
	}
}

// Seed library #5.
func TestAPackWithAnUnmappableVideoImportsNothing(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	folder := "Show.2020.S01.1080p"
	rels := f.packFiles(t, folder)
	extra := folder + "/Behind.The.Scenes.mkv"
	f.download(t, extra, fullRuntime)
	c := f.completed(f.show.ID, f.episodeIDs(), packRelease, domain.SeedUntilGoals, folder, append(rels, extra)...)

	f.app.Deliver(t, c)

	if n := len(f.imported(t)); n != 0 {
		t.Errorf("%d FileImported, want none", n)
	}
	if f.files.Exists(filepath.Join(f.layout.tv, "Show (2020) [tmdbid-1399]")) {
		t.Error("files were placed for a partial import")
	}
	imp := f.imp(t, c.Download)
	if imp.Status != domain.ImportManual {
		t.Errorf("import status = %s, want MANUAL", imp.Status)
	}
	failed := f.app.Events[events.ImportFailed]()
	if len(failed) != 1 {
		t.Fatalf("%d ImportFailed, want 1", len(failed))
	}
	if got := failed[0]; got.Download != c.Download || got.Retryable || !got.Manual || got.Reason == "" {
		t.Errorf("ImportFailed = %+v, want manual and not retryable", got)
	}
	i := slices.IndexFunc(imp.Files, func(file domain.ImportFile) bool { return file.Path == extra })
	if i < 0 || imp.Files[i].Kind != domain.FileVideo || len(imp.Files[i].Episodes) != 0 {
		t.Errorf("import files = %+v, want the unmapped video listed", imp.Files)
	}
	first := slices.IndexFunc(imp.Files, func(file domain.ImportFile) bool { return file.Path == rels[0] })
	if first < 0 || len(imp.Files[first].Episodes) != 1 || imp.Files[first].Episodes[0].Episode != f.episodes[0].ID {
		t.Errorf("import files = %+v, want the mapped videos' episodes kept for the picker", imp.Files)
	}
}

// Seed library #6.
func TestADownloadThatCompletesTwiceImportsOnce(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)
	c := f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p.mkv")

	f.app.Deliver(t, c)
	f.app.Deliver(t, c)

	if n := len(f.imported(t)); n != 1 {
		t.Errorf("%d FileImported, want 1", n)
	}
	files, err := f.repo.FilesForTitle(context.Background(), f.movie.ID)
	if err != nil || len(files) != 1 {
		t.Errorf("media files = %d, %v; want one row", len(files), err)
	}
}

// Seed library #8.
func TestReleaseSubtitlesBecomeSidecarsAndExtrasAreDropped(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	folder := "Dune.2021.1080p"
	f.download(t, folder+"/Movie.mkv", 2*time.Hour)
	for _, extra := range []string{"Movie.en.srt", "Movie.nfo", "Movie.srt"} {
		f.download(t, folder+"/"+extra, 0)
	}

	f.app.Deliver(t, f.movieDownload(domain.SeedUntilGoals, folder,
		folder+"/Movie.mkv", folder+"/Movie.en.srt", folder+"/Movie.nfo", folder+"/Movie.srt"))

	dir := filepath.Dir(f.moviePath())
	sidecar := filepath.Join(dir, "Dune (2021).en.srt")
	f.stat(t, sidecar)
	if f.files.Exists(filepath.Join(dir, "Movie.nfo")) || f.files.Exists(filepath.Join(dir, "Dune (2021).nfo")) {
		t.Error("the nfo was copied")
	}
	messages := f.imported(t)
	if len(messages) != 1 {
		t.Fatalf("%d FileImported, want 1", len(messages))
	}
	want := []events.Sidecar{{Path: sidecar, Language: "en"}}
	if !slices.Equal(messages[0].Sidecars, want) {
		t.Errorf("Sidecars = %+v, want %+v", messages[0].Sidecars, want)
	}
}

func TestARetryUsesThePathMappingSetSinceTheDownloadFinished(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	ctx := context.Background()
	const qbittorrentDownloads = "/qbittorrent/downloads"
	f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)
	c := f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p.mkv")
	c.ContentPath = filepath.Join(qbittorrentDownloads, "Dune.2021.1080p.mkv")
	f.app.Deliver(t, c)
	for f.imp(t, c.Download).Status == domain.ImportPending {
		f.retryImport()
	}

	f.downloads.Map(qbittorrentDownloads, f.layout.downloads)
	if _, err := f.service.RetryImport(ctx, c.Download); err != nil {
		t.Fatal(err)
	}
	f.app.Settle()

	if imp := f.imp(t, c.Download); imp.Status != domain.LibraryImportImported {
		t.Errorf("import = %+v, want IMPORTED after the mapping was fixed", imp)
	}
	if len(f.imported(t)) != 1 {
		t.Errorf("%d FileImported, want 1", len(f.imported(t)))
	}
}

func TestAFileErrorIsRetriedThenFailsTheImport(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)
	f.files.FailAlways(fakes.FileSystemHardlink, errors.New("disk on fire"))
	c := f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p.mkv")

	f.app.Deliver(t, c)
	for range 3 {
		if imp := f.imp(t, c.Download); imp.Status != domain.ImportPending {
			t.Fatalf("status %s before the retries ran out", imp.Status)
		}
		f.retryImport()
	}

	imp := f.imp(t, c.Download)
	if imp.Status != domain.ImportFailed || imp.LastError == "" {
		t.Errorf("import = %+v, want FAILED with the error", imp)
	}
	failed := f.app.Events[events.ImportFailed]()
	if len(failed) != 1 {
		t.Fatalf("%d ImportFailed, want 1", len(failed))
	}
	if got := failed[0]; got.Manual {
		t.Errorf("ImportFailed = %+v, want a failed import not to wait for the user", got)
	}
}

// Seed library #5, the failed part.
func TestAPackWithOnlyASampleFailsWithoutWaitingForTheUser(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	f.download(t, "Dune.2021.1080p/sample.mkv", sampleRuntime)
	c := f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p", "Dune.2021.1080p/sample.mkv")

	f.app.Deliver(t, c)

	if imp := f.imp(t, c.Download); imp.Status != domain.ImportFailed {
		t.Errorf("import status = %s, want FAILED", imp.Status)
	}
	failed := f.app.Events[events.ImportFailed]()
	if len(failed) != 1 {
		t.Fatalf("%d ImportFailed, want 1", len(failed))
	}
	if got := failed[0]; got.Manual || got.Retryable {
		t.Errorf("ImportFailed = %+v, want neither manual nor retryable", got)
	}
}

// Seed library #20.
func TestRemovingAManualImportTellsAcquisitionOnce(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	folder := "Show.2020.S01.1080p"
	rels := f.packFiles(t, folder)
	extra := folder + "/Behind.The.Scenes.mkv"
	f.download(t, extra, fullRuntime)
	c := f.completed(f.show.ID, f.episodeIDs(), packRelease, domain.SeedUntilGoals, folder, append(rels, extra)...)
	f.app.Deliver(t, c)
	ctx := context.Background()

	if err := f.service.RemoveImport(ctx, c.Download); err != nil {
		t.Fatal(err)
	}

	if imp := f.imp(t, c.Download); imp.Status != domain.ImportRemoved {
		t.Errorf("import status = %s, want REMOVED", imp.Status)
	}
	queue, err := f.service.Imports(ctx, []domain.ImportStatus{domain.ImportFailed, domain.ImportManual})
	if err != nil || len(queue) != 0 {
		t.Errorf("imports queue = %+v, %v; want it empty", queue, err)
	}
	if err := f.service.RemoveImport(ctx, c.Download); !errors.Is(err, services.ErrImportNotStopped) {
		t.Errorf("second remove = %v, want ErrImportNotStopped", err)
	}
	removed := f.app.Events[events.ImportRemoved]()
	if len(removed) != 1 {
		t.Fatalf("%d ImportRemoved, want 1", len(removed))
	}
	want := events.ImportRemoved{Download: c.Download, Title: f.show.ID, ReleaseName: packRelease}
	if got := removed[0]; got != want {
		t.Errorf("ImportRemoved = %+v, want %+v", got, want)
	}
}

func TestAManualMappingImportsTheChosenEpisodes(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	folder := "Show.2020.S01.1080p"
	odd := folder + "/Episode.One.mkv"
	f.download(t, odd, fullRuntime)
	c := f.completed(f.show.ID, f.episodeIDs()[:2], packRelease, domain.SeedUntilGoals, folder, odd, folder+"/Episode.Two.mkv")
	f.download(t, folder+"/Episode.Two.mkv", fullRuntime)
	f.app.Deliver(t, c)
	if imp := f.imp(t, c.Download); imp.Status != domain.ImportManual {
		t.Fatalf("status %s, want MANUAL", imp.Status)
	}

	_, err := f.service.ImportManually(context.Background(), c.Download, []domain.FileMapping{{Path: odd, Episodes: []domain.EpisodeID{f.episodes[0].ID}}})
	if err != nil {
		t.Fatal(err)
	}
	f.app.Settle()

	imported := f.imported(t)
	if len(imported) != 1 || imported[0].Episodes[0].Episode != f.episodes[0].ID {
		t.Fatalf("FileImported = %+v, want only S01E01", imported)
	}
	f.stat(t, filepath.Join(f.layout.tv, "Show (2020) [tmdbid-1399]", "Season 01", "Show S01E01.mkv"))
}

func TestRootFoldersMustExistAndReportTheHardlinkCheck(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	ctx := context.Background()
	if _, err := f.service.AddRootFolder(ctx, domain.MediaKindMovie, "/media/missing"); !errors.Is(err, services.ErrInvalidRootFolder) {
		t.Errorf("missing folder err = %v", err)
	}
	if _, err := f.service.AddRootFolder(ctx, domain.MediaKindMovie, f.layout.movies); !errors.Is(err, services.ErrRootFolderExists) {
		t.Errorf("duplicate err = %v", err)
	}

	check, err := f.service.HardlinkCheck(ctx)
	if err != nil || check.Problem == "" {
		t.Errorf("check = %+v, %v; want a problem while qBittorrent's path is unknown", check, err)
	}
}

func TestRootFoldersCountTheTitlesInThem(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	f.download(t, "Dune.2021.1080p/Dune.2021.1080p.mkv", 2*time.Hour)
	f.app.Deliver(t, f.movieDownload(domain.SeedUntilGoals, "Dune.2021.1080p", "Dune.2021.1080p/Dune.2021.1080p.mkv"))

	check, err := f.service.HardlinkCheck(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, folder := range check.Folders {
		counts[folder.Path] = folder.TitleCount
	}
	if counts[f.layout.movies] != 1 || counts[f.layout.tv] != 0 {
		t.Errorf("title counts = %v, want 1 in the movies root and 0 in the TV root", counts)
	}
}

func (f *importFixture) deleted(t *testing.T) []events.FileDeleted {
	t.Helper()
	return f.app.Events[events.FileDeleted]()
}

func (f *importFixture) importTwoEpisodes(t *testing.T) []events.FileImported {
	t.Helper()
	f.importEpisode(t, oldEpisodeRelease, oldEpisodeRelease+".mkv", f.episodes[0].ID)
	f.importEpisode(t, "Show.2020.S01E02.720p.HDTV.x264-OLD", "Show.2020.S01E02.720p.HDTV.x264-OLD.mkv", f.episodes[1].ID)
	return f.imported(t)
}

func (f *importFixture) removeTitle(t *testing.T, deleteFiles bool) {
	t.Helper()
	f.app.Deliver(t, events.TitleRemoved{Title: f.show.ID, DeleteFiles: deleteFiles})
}

// unstampETags clears every stored ETag, as migration 00005 does.
func (f *importFixture) unstampETags(t *testing.T) {
	t.Helper()
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		_, err := database.Tables(ctx, f.db).MediaFiles.AllRows().Update(ctx, ant.Set(&models.MediaFiles.ETag, ""))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *importFixture) etag(t *testing.T, file domain.MediaFile) string {
	t.Helper()
	source, err := f.repo.SourceForProcessing(context.Background(), file.ID)
	if err != nil {
		t.Fatal(err)
	}
	return source.ETag
}

// libraryFile writes a video or subtitle that is already in the library, with the given runtime.
func (f *importFixture) libraryFile(t *testing.T, path string, runtime time.Duration) string {
	t.Helper()
	if err := f.files.MkdirAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := f.files.WriteFile(path, []byte("content of "+path)); err != nil {
		t.Fatal(err)
	}
	if runtime > 0 {
		f.prober.Set(path, domain.MediaInfo{Duration: domain.Duration(runtime), Container: "matroska", Width: 1920, Height: 1080})
	}
	return path
}

func (f *importFixture) scan(t *testing.T) {
	t.Helper()
	if _, err := f.service.StartScan(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.app.Settle()
}

func (f *importFixture) foldersFound(t *testing.T) []events.FolderFound {
	t.Helper()
	return f.app.Events[events.FolderFound]()
}

func (f *importFixture) matchFolder(t *testing.T, folder string, title domain.TitleID) {
	t.Helper()
	f.app.Deliver(t, events.ScanFolderMatched{Folder: folder, Title: title})
}

// seedEpisodeFile stores a show file for the given episodes at its conventional path, with an English sidecar.
func (f *importFixture) seedEpisodeFile(t *testing.T, episodes ...domain.EpisodeRef) domain.MediaFile {
	t.Helper()
	first := episodes[0]
	path := filepath.Join(f.layout.tv, showFolder, fmt.Sprintf("Season %02d", first.Season), fmt.Sprintf("Show S%02dE%02d.mkv", first.Season, first.Number))
	f.libraryFile(t, path, fullRuntime)
	f.libraryFile(t, path[:len(path)-len(filepath.Ext(path))]+".en.srt", 0)
	file := domain.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: f.show.ID, Episodes: episodes, RootFolder: f.layout.tv, Path: path,
		Size: 1, Quality: quality, Origin: domain.OriginDownload, ImportedAt: time.Now().UTC(),
	}
	f.library.Put(file, "etag")
	return file
}

func (f *importFixture) changeGroup(t *testing.T, moves ...events.EpisodeMove) {
	t.Helper()
	f.app.Deliver(t, events.EpisodeGroupChanged{Title: f.show.ID, GroupID: "group", Moves: moves})
}

func (f *importFixture) renamed(t *testing.T) []events.FileRenamed {
	t.Helper()
	return f.app.Events[events.FileRenamed]()
}

func (f *importFixture) seedStored(t *testing.T, file domain.MediaFile) domain.MediaFile {
	t.Helper()
	if file.ID == "" {
		file.ID = domain.NewID[domain.MediaFileID]()
	}
	file.Quality, file.Origin = quality, domain.OriginDownload
	if file.Episodes == nil {
		file.Episodes = []domain.EpisodeRef{}
	}
	f.library.Put(file, "etag")
	return file
}

func (f *importFixture) seedMovie(t *testing.T, size int64, runtime time.Duration, age time.Duration) domain.MediaFile {
	t.Helper()
	return f.seedStored(t, domain.MediaFile{
		Title: f.movie.ID, RootFolder: f.layout.movies, Path: moviePath, Size: size,
		MediaInfo: domain.MediaInfo{Duration: domain.Duration(runtime)}, ImportedAt: storageNow.Add(-age),
	})
}

func (f *importFixture) seedEpisode(t *testing.T, season, number int, age time.Duration) domain.MediaFile {
	t.Helper()
	ref := domain.EpisodeRef{Episode: domain.NewID[domain.EpisodeID](), Season: season, Number: number}
	if season == 1 {
		ref.Episode = f.episodes[number-1].ID
	}
	return f.seedStored(t, domain.MediaFile{
		Title: f.show.ID, RootFolder: f.layout.tv, Path: episodePath(season, number), Size: gib,
		MediaInfo: domain.MediaInfo{Duration: domain.Duration(fullRuntime)}, Episodes: []domain.EpisodeRef{ref},
		ImportedAt: storageNow.Add(-age),
	})
}

func (f *importFixture) syncPlays(t *testing.T, plays ...clients.PlayRecord) {
	t.Helper()
	f.jellyfin.SetPlays(plays)
	if err := f.service.SyncWatchHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f *importFixture) storage(t *testing.T) services.StorageOverview {
	t.Helper()
	o, err := f.service.Storage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// importMP4 imports Dune as an .mp4 and returns its record.
func (f *importFixture) importMP4(t *testing.T, content string) domain.MediaFile {
	t.Helper()
	return f.importMP4With(t, content, movieStreams())
}

func (f *importFixture) importMP4With(t *testing.T, content string, streams []domain.Stream) domain.MediaFile {
	t.Helper()
	rel := "Dune.2021.1080p.mp4"
	source := f.download(t, rel, movieRuntime)
	if err := f.files.WriteFile(source, []byte(content)); err != nil {
		t.Fatal(err)
	}
	f.prober.Set(source, domain.MediaInfo{Container: "mov,mp4", Duration: domain.Duration(movieRuntime), Streams: streams})
	f.app.Deliver(t, f.movieDownload(domain.DontSeed, rel))
	imported := f.imported(t)
	file, err := f.repo.File(context.Background(), imported[len(imported)-1].MediaFile)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// stage writes a transcode of the file into its staging dir, as Transcode's upload would.
func (f *importFixture) stage(t *testing.T, file domain.MediaFile) events.TranscodeVerified {
	t.Helper()
	ctx := context.Background()
	source, err := f.repo.SourceForProcessing(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.NewID[domain.JobID]()
	staged := filepath.Join(source.StagingDir, string(job)+".mkv")
	if err := f.files.MkdirAll(source.StagingDir); err != nil {
		t.Fatal(err)
	}
	if err := f.files.WriteFile(staged, []byte("hevc transcode")); err != nil {
		t.Fatal(err)
	}
	streams := movieStreams()
	streams[0].Codec = domain.VideoCodecHEVC
	f.prober.Set(staged, domain.MediaInfo{Container: "matroska,webm", Duration: domain.Duration(movieRuntime + 200*time.Millisecond), Streams: streams})
	sum, err := f.hasher.SHA256(staged)
	if err != nil {
		t.Fatal(err)
	}
	return events.TranscodeVerified{
		Job: job, MediaFile: file.ID, StagedPath: staged, SHA256: sum, SourceETag: source.ETag,
		Stats: events.TranscodeStats{OldSize: file.Size, VideoCodec: domain.VideoCodecHEVC, DroppedAudio: []int{}, DroppedSubs: []int{}},
	}
}

func (f *importFixture) rejections(t *testing.T) []events.TranscodeSwapRejected {
	t.Helper()
	return f.app.Events[events.TranscodeSwapRejected]()
}

// fileEvents are the FileImported and FileDeleted events in the order they were published.
func (f *importFixture) fileEvents() []domain.Message {
	return slices.DeleteFunc(f.app.Events[domain.Message](), func(m domain.Message) bool {
		return m.Type() != events.TypeFileImported && m.Type() != events.TypeFileDeleted
	})
}

func (f *importFixture) importEpisode(t *testing.T, release, file string, episodes ...domain.EpisodeID) events.DownloadCompleted {
	t.Helper()
	f.download(t, file, fullRuntime)
	c := f.completed(f.show.ID, episodes, release, domain.SeedUntilGoals, file)
	f.app.Deliver(t, c)
	return c
}
