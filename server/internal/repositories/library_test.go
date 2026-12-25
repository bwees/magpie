package repositories_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/apperr"
)

const (
	moviesRoot = "/media/movies"
	tvRoot     = "/media/tv"
	oldETag    = "99-1900-1600000000"
	newETag    = "100-2000-1700000000"
)

// libraryWorld has a movie with two files, a transcoded movie, and a series of 10 episodes. Seven of them have
// a file, and six of those files are available.
type libraryWorld struct {
	repo                        *repositories.LibraryRepository
	oldFile, newFile, transcode domain.MediaFile
	series                      domain.TitleID
	episodes                    []domain.EpisodeRef
}

func newLibraryWorld(t *testing.T) libraryWorld {
	t.Helper()
	d := databasetest.Open(t)
	stored := seeds.NewLibrary(t, d)
	importedAt := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	put := func(title domain.TitleID, root, etag string, age int, change func(*domain.MediaFile)) domain.MediaFile {
		id := domain.NewID[domain.MediaFileID]()
		file := domain.MediaFile{
			ID: id, Title: title, Episodes: []domain.EpisodeRef{}, RootFolder: root, Path: filepath.Join(root, string(id)+".mkv"),
			Size: 1 << 30, OSHash: string(id), Origin: domain.OriginDownload, ImportedAt: importedAt.Add(time.Duration(age) * time.Minute),
		}
		change(&file)
		stored.Put(file, etag)
		return file
	}
	movie, plain := domain.NewID[domain.TitleID](), func(*domain.MediaFile) {}
	w := libraryWorld{
		repo:      repositories.NewLibraryRepository(d),
		oldFile:   put(movie, moviesRoot, oldETag, 0, plain),
		newFile:   put(movie, moviesRoot, newETag, 60, plain),
		transcode: put(domain.NewID[domain.TitleID](), moviesRoot, newETag, 0, func(f *domain.MediaFile) { f.Transcoded = true }),
		series:    domain.NewID[domain.TitleID](),
	}
	for number := 1; number <= 10; number++ {
		episode := domain.EpisodeRef{Episode: domain.NewID[domain.EpisodeID](), Season: 1, Number: number}
		w.episodes = append(w.episodes, episode)
		if number <= 7 {
			put(w.series, tvRoot, newETag, number, func(f *domain.MediaFile) {
				f.Episodes, f.Available = []domain.EpisodeRef{episode}, number <= 6
			})
		}
	}
	return w
}

func TestLibraryFindsAFile(t *testing.T) {
	ctx, w := t.Context(), newLibraryWorld(t)
	unknown := domain.NewID[domain.MediaFileID]()

	got, err := w.repo.File(ctx, w.newFile.ID)
	if err != nil || got.Path != w.newFile.Path || got.OSHash != w.newFile.OSHash || got.Origin != w.newFile.Origin {
		t.Errorf("File = %+v, %v; want %+v", got, err, w.newFile)
	}
	if _, err := w.repo.File(ctx, unknown); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown file: %v, want ErrNotFound", err)
	}
	got, err = w.repo.FileForEpisode(ctx, w.episodes[0].Episode)
	if err != nil || got.Title != w.series || !slices.Equal(got.Episodes, w.episodes[:1]) {
		t.Errorf("FileForEpisode = %+v, %v; want the file of %+v", got, err, w.episodes[0])
	}
	if _, err := w.repo.FileForEpisode(ctx, w.episodes[9].Episode); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("episode without a file: %v, want ErrNotFound", err)
	}
}

func TestLibraryListsTheFilesOfTitles(t *testing.T) {
	ctx, w := t.Context(), newLibraryWorld(t)
	movie, transcoded, withoutFiles := w.newFile.Title, w.transcode.Title, domain.NewID[domain.TitleID]()
	yes, no := true, false
	for _, tc := range []struct {
		name   string
		titles []domain.TitleID
		filter domain.FileFilter
		want   []domain.MediaFileID
	}{
		{"in the order of the titles, the newest first", []domain.TitleID{transcoded, withoutFiles, movie}, domain.FileFilter{}, []domain.MediaFileID{w.transcode.ID, w.newFile.ID, w.oldFile.ID}},
		{"not transcoded", []domain.TitleID{transcoded, movie}, domain.FileFilter{Transcoded: &no}, []domain.MediaFileID{w.newFile.ID, w.oldFile.ID}},
		{"transcoded", []domain.TitleID{transcoded, movie}, domain.FileFilter{Transcoded: &yes}, []domain.MediaFileID{w.transcode.ID}},
		{"no titles", nil, domain.FileFilter{}, []domain.MediaFileID{}},
	} {
		got, err := w.repo.FilesForTitles(ctx, tc.titles, tc.filter)
		if err != nil || got == nil || !slices.Equal(fileIDs(got), tc.want) {
			t.Errorf("%s: files = %v, %v; want %v", tc.name, fileIDs(got), err, tc.want)
		}
	}
	for title, want := range map[domain.TitleID][]domain.MediaFileID{movie: {w.newFile.ID, w.oldFile.ID}, withoutFiles: {}} {
		if got, err := w.repo.FilesForTitle(ctx, title); err != nil || !slices.Equal(fileIDs(got), want) {
			t.Errorf("FilesForTitle = %v, %v; want %v", fileIDs(got), err, want)
		}
	}
}

func fileIDs(files []domain.MediaFile) []domain.MediaFileID {
	ids := make([]domain.MediaFileID, len(files))
	for i, f := range files {
		ids[i] = f.ID
	}
	return ids
}

func TestLibrarySourceForProcessingHasTheETagOfItsFile(t *testing.T) {
	ctx, w := t.Context(), newLibraryWorld(t)
	for etag, file := range map[string]domain.MediaFile{oldETag: w.oldFile, newETag: w.newFile} {
		got, err := w.repo.SourceForProcessing(ctx, file.ID)
		if err != nil || got.Path != file.Path || got.ETag != etag || got.Size != file.Size || got.StagingDir != filepath.Join(moviesRoot, repositories.StagingDirName) {
			t.Errorf("SourceForProcessing = %+v, %v; want %s with the ETag %s", got, err, file.Path, etag)
		}
	}
	if _, err := w.repo.SourceForProcessing(ctx, domain.NewID[domain.MediaFileID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown file: %v, want ErrNotFound", err)
	}
}

func TestLibraryAvailableEpisodes(t *testing.T) {
	ctx, w := t.Context(), newLibraryWorld(t)
	want := []domain.EpisodeID{}
	for _, e := range w.episodes[:6] {
		want = append(want, e.Episode)
	}
	if got, err := w.repo.AvailableEpisodes(ctx, w.series); err != nil || !slices.Equal(got, want) {
		t.Errorf("AvailableEpisodes = %v, %v; want %v", got, err, want)
	}
	if got, err := w.repo.AvailableEpisodes(ctx, domain.NewID[domain.TitleID]()); err != nil || len(got) != 0 {
		t.Errorf("AvailableEpisodes without files = %v, %v; want none", got, err)
	}
}
