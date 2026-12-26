package repositories_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
)

var grabbedAt = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)

func TestDownloadsAreListedNewestFirst(t *testing.T) {
	ctx := context.Background()
	d := databasetest.Open(t)
	acquisition, repo := seeds.NewAcquisition(t, d), repositories.NewAcquisitionRepository(d)
	movie, series := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	put := func(title domain.TitleID, at time.Time, removedAt *time.Time) domain.DownloadID {
		id := domain.NewID[domain.DownloadID]()
		acquisition.PutDownload(domain.Download{
			ID: id, Title: title, ReleaseName: "Release.1080p.WEB-DL", State: domain.DownloadStateDownloading,
			SeedingMode: domain.SeedUntilGoals, GrabbedAt: at, RemovedAt: removedAt,
		})
		return id
	}
	removedAt := grabbedAt.Add(time.Hour)
	first := put(movie, grabbedAt, nil)
	removed := put(movie, grabbedAt.Add(time.Minute), &removedAt)
	last := put(series, grabbedAt.Add(2*time.Minute), nil)

	assert := func(what string, got []domain.Download, err error, want ...domain.DownloadID) {
		t.Helper()
		ids := []domain.DownloadID{}
		for _, download := range got {
			ids = append(ids, download.ID)
		}
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("%s = %v, %v, want %v", what, ids, err, want)
		}
	}
	active, err := repo.ActiveDownloads(ctx)
	assert("ActiveDownloads", active, err, last, first)
	ofMovie, err := repo.DownloadsForTitle(ctx, movie)
	assert("DownloadsForTitle", ofMovie, err, removed, first)
}

func TestTheBlocklistIsOfOneTitleOrOfAllNewestFirst(t *testing.T) {
	d := databasetest.Open(t)
	acquisition, repo := seeds.NewAcquisition(t, d), repositories.NewAcquisitionRepository(d)
	movie, series := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	expires := grabbedAt.Add(24 * time.Hour)
	for _, e := range []domain.BlocklistEntry{
		{ID: "older", Title: movie, InfoHash: "a1", Reason: domain.BlocklistBlockedFile, At: grabbedAt},
		{ID: "series", Title: series, InfoHash: "b2", Reason: domain.BlocklistUser, At: grabbedAt.Add(2 * time.Hour)},
		{ID: "newer", Title: movie, InfoHash: "c3", Reason: domain.BlocklistMetadataTimeout, At: grabbedAt.Add(time.Hour), ExpiresAt: &expires},
	} {
		acquisition.PutBlocklistEntry(e)
	}

	for title, want := range map[domain.TitleID][]string{movie: {"newer", "older"}, "": {"series", "newer", "older"}} {
		got, err := repo.Blocklist(context.Background(), title)
		ids := []string{}
		for _, e := range got {
			ids = append(ids, e.ID)
		}
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("Blocklist(%q) = %v, %v, want %v", title, ids, err, want)
		}
	}
}

func TestAProfileThatRefusesUpgradesStopsThemForItsFiles(t *testing.T) {
	ctx := context.Background()
	d := databasetest.Open(t)
	repo := repositories.NewAcquisitionRepository(d)
	locked := domain.Profile{ID: domain.NewID[domain.ProfileID](), Name: "archive"}
	seeds.NewAcquisition(t, d).PutProfile(locked)
	score := domain.FileScore{
		File: domain.NewID[domain.MediaFileID](), Title: domain.NewID[domain.TitleID](), Profile: locked.ID,
		Quality: domain.Quality{ID: 3, Name: "WEBDL-1080p", Source: "WEBDL", Resolution: 1080}, CFScore: 1700, CutoffMet: true, Origin: domain.OriginDownload,
	}
	if err := d.Write(ctx, func(ctx context.Context) error { return repo.SaveFileScore(ctx, score, grabbedAt) }); err != nil {
		t.Fatal(err)
	}

	got, err := repo.CutoffStatuses(ctx, score.Title)
	want := []domain.CutoffStatus{{File: score.File, Quality: score.Quality, CFScore: score.CFScore, CutoffMet: true, UpgradesAllowed: false}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("CutoffStatuses = %+v, %v, want %+v", got, err, want)
	}
}
