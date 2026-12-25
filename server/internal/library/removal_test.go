package library_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/library"
	"magpie/internal/library/api"
)

func (f *importFixture) deleted(t *testing.T) []api.FileDeleted {
	t.Helper()
	return f.app.Events[api.FileDeleted]()
}

func (f *importFixture) importTwoEpisodes(t *testing.T) []api.FileImported {
	t.Helper()
	f.importEpisode(t, oldEpisodeRelease, oldEpisodeRelease+".mkv", f.episodes[0].ID)
	f.importEpisode(t, "Show.2020.S01E02.720p.HDTV.x264-OLD", "Show.2020.S01E02.720p.HDTV.x264-OLD.mkv", f.episodes[1].ID)
	return f.imported(t)
}

func (f *importFixture) removeTitle(t *testing.T, deleteFiles bool) {
	t.Helper()
	f.app.Deliver(t, catalogapi.TitleRemoved{Title: f.show.ID, DeleteFiles: deleteFiles})
}

func TestAnAdminDeletesAFileFromDisk(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	f.download(t, "Dune.2021.1080p.mkv", 2*time.Hour)
	f.app.Deliver(t, f.movieDownload(acquisitionapi.SeedUntilGoals, "Dune.2021.1080p.mkv"))
	file := f.imported(t)[0]
	path := "/api/library/files/" + string(file.MediaFile)

	if rec := f.as(false).Do(http.MethodDelete, path, nil); rec.Code != http.StatusForbidden {
		t.Errorf("requester delete = %d, want 403", rec.Code)
	}
	if rec := f.as(true).Do(http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if f.files.Exists(file.Path) {
		t.Error("the file is still on disk")
	}
	if got := f.deleted(t); len(got) != 1 || got[0].MediaFile != file.MediaFile || got[0].Reason != api.DeleteRemoved {
		t.Errorf("FileDeleted = %+v, want one REMOVED", got)
	}
	if rec := f.as(true).Do(http.MethodDelete, path, nil); rec.Code != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", rec.Code)
	}
}

// Seed library #17.
func TestRemovingATitleWithoutItsFilesUnlinksThem(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	imported := f.importTwoEpisodes(t)

	f.removeTitle(t, false)

	for _, file := range imported {
		if !f.files.Exists(file.Path) {
			t.Errorf("%s was deleted from disk", file.Path)
		}
	}
	if files, err := f.repo.FilesForTitle(context.Background(), f.show.ID); err != nil || len(files) != 0 {
		t.Errorf("files = %+v, %v; want no records", files, err)
	}
	got := f.deleted(t)
	if len(got) != len(imported) {
		t.Fatalf("FileDeleted = %+v, want one per file", got)
	}
	for _, d := range got {
		if d.Reason != api.DeleteTitleRemoved {
			t.Errorf("reason = %s, want TITLE_REMOVED", d.Reason)
		}
	}
}

func TestRemovingATitleWithItsFilesDeletesThemAndSkipsMissingOnes(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	imported := f.importTwoEpisodes(t)
	if err := f.files.Remove(imported[0].Path); err != nil {
		t.Fatal(err)
	}

	f.removeTitle(t, true)
	f.removeTitle(t, true)

	for _, file := range imported {
		if f.files.Exists(file.Path) {
			t.Errorf("%s is still on disk", file.Path)
		}
	}
	if got := f.deleted(t); len(got) != len(imported) {
		t.Errorf("FileDeleted = %d, want one per file however often the title is removed", len(got))
	}
}

func TestRemovingARootFolderStopsTrackingItsFilesAndKeepsThemOnDisk(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	imported := f.importTwoEpisodes(t)
	ctx := context.Background()
	folders, err := f.repo.RootFolders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tv := folders[slices.IndexFunc(folders, func(r library.RootFolder) bool { return r.Path == f.layout.tv })]

	if rec := f.as(true).Do(http.MethodDelete, "/api/library/root-folders/"+tv.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}

	for _, file := range imported {
		if !f.files.Exists(file.Path) {
			t.Errorf("%s was deleted from disk", file.Path)
		}
	}
	if files, err := f.repo.FilesForTitle(ctx, f.show.ID); err != nil || len(files) != 0 {
		t.Errorf("files = %+v, %v; want no records", files, err)
	}
	got := f.deleted(t)
	if len(got) != len(imported) {
		t.Fatalf("FileDeleted = %+v, want one per file", got)
	}
	for _, d := range got {
		if d.Reason != api.DeleteRootFolderRemoved {
			t.Errorf("reason = %s, want ROOT_FOLDER_REMOVED", d.Reason)
		}
	}
	if folders, err := f.repo.RootFolders(ctx); err != nil || len(folders) != 1 || folders[0].Path != f.layout.movies {
		t.Errorf("root folders = %+v, %v; want only the movies root", folders, err)
	}
}
