package library_test

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

const migratedRelease = "Dune.2021.2160p.UHD.BluRay.REMUX.HDR.HEVC.Atmos-FGT"

var (
	migratedAddedAt = time.Date(2022, 1, 2, 3, 4, 5, 0, time.UTC)
	remux2160p      = domain.Quality{ID: 31, Name: "Remux-2160p", Source: "BLURAY", Resolution: 2160}
)

func TestAResumedFileImportKeepsItsIDsAndLeavesOutAMissingFile(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	ctx := context.Background()
	roots := []domain.ImportRootFolder{
		{Source: "radarr:rootfolder:1", Kind: domain.MediaKindMovie, Path: f.layout.movies},
		{Source: "sonarr:rootfolder:1", Kind: domain.MediaKindSeries, Path: f.layout.tv},
	}
	movie := domain.ImportMediaFile{
		Source: "radarr:moviefile:1", Title: f.movie.ID, Quality: remux2160p, AddedAt: migratedAddedAt,
		Path: f.libraryFile(t, filepath.Join(f.layout.movies, "Dune (2021)", "Dune.mkv"), movieRuntime),
	}
	episode := domain.ImportMediaFile{
		Source: "sonarr:episodefile:1", Title: f.show.ID, Episodes: []domain.EpisodeID{f.episodes[0].ID}, Quality: quality, AddedAt: migratedAddedAt,
		Path: f.libraryFile(t, filepath.Join(f.layout.tv, "Show", "Season 01", "Show.S01E01.mkv"), fullRuntime),
	}
	gone := movie
	gone.Source, gone.Path = "radarr:moviefile:2", filepath.Join(f.layout.movies, "Gone", "Gone.mkv")
	run := func(files ...domain.ImportMediaFile) map[domain.SourceKey]domain.MediaFileID {
		if err := f.service.ImportRootFolders(ctx, roots); err != nil {
			t.Fatal(err)
		}
		ids, err := f.service.ImportMediaFiles(ctx, files)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}

	first := run(movie)
	resumed := run(movie, gone, episode)

	if folders, err := f.repo.RootFolders(ctx); err != nil || len(folders) != len(roots) {
		t.Errorf("root folders = %+v, %v; want each one time", folders, err)
	}
	movieID, episodeID := first[movie.Source], resumed[episode.Source]
	if movieID == "" || episodeID == "" || episodeID == movieID {
		t.Fatalf("IDs = %v, then %v; want one for each file", first, resumed)
	}
	if want := (map[domain.SourceKey]domain.MediaFileID{movie.Source: movieID, episode.Source: episodeID}); !maps.Equal(resumed, want) {
		t.Errorf("resumed = %v, want %v without the missing file", resumed, want)
	}
}

func TestMigratedFileIsLinkedInPlaceWithItsReleaseNameQualityAndSidecars(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	ctx := context.Background()
	dir := filepath.Join(f.layout.movies, "Dune (2021)")
	video := f.libraryFile(t, filepath.Join(dir, "Dune.mkv"), movieRuntime)
	subtitles := f.libraryFile(t, filepath.Join(dir, "Dune.en.srt"), 0)

	ids, err := f.service.ImportMediaFiles(ctx, []domain.ImportMediaFile{{
		Source: "radarr:moviefile:7", Title: f.movie.ID, Path: video, Size: 1, Quality: remux2160p,
		ReleaseName: migratedRelease, AddedAt: migratedAddedAt,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ImportMediaFiles(ctx, []domain.ImportMediaFile{{Source: "radarr:moviefile:7", Title: f.movie.ID, Path: video}}); err != nil {
		t.Fatal(err)
	}

	f.stat(t, video)
	imported := f.imported(t)
	if len(imported) != 1 {
		t.Fatalf("%d FileImported, want 1", len(imported))
	}
	got := imported[0]
	if got.MediaFile != ids["radarr:moviefile:7"] || got.Origin != domain.OriginMigration || got.Download != nil || got.Path != video {
		t.Errorf("FileImported = %+v, want the file linked in place with origin MIGRATION", got)
	}
	if got.Quality != remux2160p || got.ReleaseName != migratedRelease || got.OSHash == "" {
		t.Errorf("FileImported = %+v, want Remux-2160p from %s", got, migratedRelease)
	}
	if want := []events.Sidecar{{Path: subtitles, Language: "en"}}; !slices.Equal(got.Sidecars, want) {
		t.Errorf("sidecars = %+v, want %+v", got.Sidecars, want)
	}
	files, err := f.repo.FilesForTitle(ctx, f.movie.ID)
	if err != nil || len(files) != 1 || !files[0].ImportedAt.Equal(migratedAddedAt) {
		t.Errorf("files = %+v, %v; want one imported at %s", files, err, migratedAddedAt)
	}
}

func TestMigratedEpisodeFileCarriesTheEpisodesNumbering(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	video := f.libraryFile(t, filepath.Join(f.layout.tv, "Show", "Season 01", "Show - S01E02.mkv"), fullRuntime)

	_, err := f.service.ImportMediaFiles(context.Background(), []domain.ImportMediaFile{{
		Source: "sonarr:episodefile:3", Title: f.show.ID, Episodes: []domain.EpisodeID{f.episodes[1].ID}, Path: video, Quality: quality,
	}})
	if err != nil {
		t.Fatal(err)
	}
	imported := f.imported(t)
	want := []domain.EpisodeRef{{Episode: f.episodes[1].ID, Season: 1, Number: 2}}
	if len(imported) != 1 || !slices.Equal(imported[0].Episodes, want) {
		t.Fatalf("FileImported = %+v, want episodes %+v", imported, want)
	}
}

func TestAMigratedFileIsRenamedWithItsSidecarsWhenAsked(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	dir := filepath.Join(f.layout.movies, "dune")
	video := f.libraryFile(t, filepath.Join(dir, "dune.mkv"), movieRuntime)
	f.libraryFile(t, filepath.Join(dir, "dune.en.srt"), 0)

	_, err := f.service.ImportMediaFiles(context.Background(), []domain.ImportMediaFile{{
		Source: "radarr:moviefile:8", Title: f.movie.ID, Path: video, Quality: remux2160p, Rename: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(f.layout.movies, "Dune (2021) [tmdbid-438631]", "Dune (2021).mkv")
	f.stat(t, target)
	imported := f.imported(t)
	want := []events.Sidecar{{Path: filepath.Join(f.layout.movies, "Dune (2021) [tmdbid-438631]", "Dune (2021).en.srt"), Language: "en"}}
	if len(imported) != 1 || imported[0].Path != target || !slices.Equal(imported[0].Sidecars, want) {
		t.Fatalf("FileImported = %+v, want the renamed file at %s with its subtitle", imported, target)
	}
	if _, err := f.files.Stat(dir); err == nil {
		t.Errorf("the emptied folder %s is still there", dir)
	}
}

func TestImportedRootFolderMustBeReachable(t *testing.T) {
	f := newImportFixture(t, twoDevices)
	err := f.service.ImportRootFolders(context.Background(), []domain.ImportRootFolder{{Source: "sonarr:rootfolder:2", Kind: domain.MediaKindSeries, Path: "/media/anime"}})
	if err == nil {
		t.Fatal("an unreachable root folder was imported")
	}
}
