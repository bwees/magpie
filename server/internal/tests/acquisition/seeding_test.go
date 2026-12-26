package acquisition_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"
)

const (
	savePath    = "/downloads"
	contentPath = savePath + "/movie"
	globalRatio = 2.0
	globalDays  = 14
	day         = 24 * time.Hour
)

func imported(id domain.DownloadID) events.FileImported {
	return events.FileImported{
		MediaFile: domain.NewID[domain.MediaFileID](), Title: domain.NewID[domain.TitleID](),
		Download: &id, Origin: domain.OriginDownload,
	}
}

// Seed acquisition #19.
func TestASeedingDownloadIsRemovedWithItsDataOnceTheRatioGoalIsMet(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName)
	hash := magnetHash(acceptedName)

	f.app.Deliver(t, imported(id))
	if len(f.qbit.Deletions()) != 0 {
		t.Fatalf("deletions = %+v, want the torrent to keep seeding", f.qbit.Deletions())
	}
	if d := f.download(t, id); d.State != domain.DownloadStateImported || d.RemovedAt != nil {
		t.Errorf("download = %+v, want IMPORTED and still in qBittorrent", d)
	}

	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Ratio = globalRatio - 0.1 })
	f.checkGoals(t)
	if len(f.qbit.Deletions()) != 0 || len(f.disk.removed) != 0 {
		t.Fatal("removed before the ratio goal")
	}
	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Ratio = globalRatio })
	f.checkGoals(t)

	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v, want the torrent with its data", f.qbit.Deletions())
	}
	if !slices.Equal(f.disk.removed, []string{contentPath}) {
		t.Errorf("removed = %v, want the torrent's folder", f.disk.removed)
	}
	if d := f.download(t, id); d.State != domain.DownloadStateImported || d.RemovedAt == nil {
		t.Errorf("download = %+v, want IMPORTED and removed", d)
	}
	removed := waitFor[events.DownloadRemoved](t, f, 1)[0]
	if removed.Download != id {
		t.Errorf("DownloadRemoved = %+v, want download %s", removed, id)
	}
}

func TestTheSeedingTimeGoalAlsoRemovesTheDownload(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName)
	hash := magnetHash(acceptedName)
	f.app.Deliver(t, imported(id))

	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.SeedingTime = globalDays*day - time.Minute })
	f.checkGoals(t)
	if len(f.qbit.Deletions()) != 0 {
		t.Fatal("removed before the seeding time goal")
	}
	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.SeedingTime = globalDays * day })
	f.app.Advance(services.SeedingGoalCheckInterval)

	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v", f.qbit.Deletions())
	}
}

func TestAnIndexerGoalWinsOverTheGlobalGoal(t *testing.T) {
	f := newSearchFixture(t)
	ratio := 1.0
	f.overrideIndexer(t, func(s *domain.IndexerSettings) { s.SeedRatio = &ratio })
	id := f.completedDownload(t, acceptedName)
	hash := magnetHash(acceptedName)
	f.app.Deliver(t, imported(id))

	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Ratio = ratio })
	f.checkGoals(t)

	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v, want removal at the indexer's ratio", f.qbit.Deletions())
	}
}

// Seed acquisition #20.
func TestADontSeedDownloadIsRemovedWithItsFolderOnImport(t *testing.T) {
	f := newSearchFixture(t)
	f.setSeeding(t, domain.DontSeed)
	id := f.completedDownload(t, acceptedName)

	f.app.Deliver(t, imported(id))
	f.app.Deliver(t, imported(id))

	want := []fakes.Deletion{{Hash: magnetHash(acceptedName), DeleteFiles: true}}
	if !slices.Equal(f.qbit.Deletions(), want) {
		t.Errorf("deletions = %+v, want %+v once", f.qbit.Deletions(), want)
	}
	if !slices.Equal(f.disk.removed, []string{contentPath}) {
		t.Errorf("removed = %v, want the torrent's folder once", f.disk.removed)
	}
	if d := f.download(t, id); d.State != domain.DownloadStateImported || d.RemovedAt == nil {
		t.Errorf("download = %+v, want IMPORTED and removed", d)
	}
}

// Seed acquisition #20, with an indexer override.
func TestAnIndexerOverrideKeepsSeedingDespiteAGlobalDontSeed(t *testing.T) {
	f := newSearchFixture(t)
	f.setSeeding(t, domain.DontSeed)
	f.overrideIndexer(t, func(s *domain.IndexerSettings) { s.SeedingOverride = domain.OverrideSeedUntilGoals })
	id := f.completedDownload(t, acceptedName)

	f.app.Deliver(t, imported(id))

	if len(f.qbit.Deletions()) != 0 {
		t.Errorf("deletions = %+v, want the torrent to stay", f.qbit.Deletions())
	}
}

// Seed acquisition #21, the indexer override part.
func TestDownloadCompletedCarriesTheIndexerOverride(t *testing.T) {
	f := newSearchFixture(t)
	f.overrideIndexer(t, func(s *domain.IndexerSettings) { s.SeedingOverride = domain.OverrideDontSeed })

	f.completedDownload(t, acceptedName)

	completed := waitFor[events.DownloadCompleted](t, f, 1)[0]
	if completed.SeedingMode != domain.DontSeed || completed.InfoHash != magnetHash(acceptedName) {
		t.Errorf("DownloadCompleted = %+v, want DONT_SEED from the indexer and the info hash", completed)
	}
}

func TestDownloadOptionsCarryTheGlobalSeedingSettings(t *testing.T) {
	f := newSearchFixture(t)
	handler := serve(f.app, admin())
	const path = "/api/acquisition/download-options"

	if got := decode[dtos.DownloadOptionsResponse](t, do(handler, http.MethodGet, path, "")); got.SeedingMode != domain.SeedUntilGoals ||
		got.SeedRatio != services.DefaultSeedRatio || got.SeedDays != services.DefaultSeedDays {
		t.Errorf("defaults = %+v, want seed until ratio 2 or 14 days", got)
	}
	body := `{"blockedFilesEnabled":true,"blockedPatterns":[],"metadataTimeoutMinutes":5,"stalledLimitMinutes":360,"seedingMode":"DONT_SEED","seedRatio":1.5,"seedDays":7}`
	if rec := do(handler, http.MethodPut, path, body); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	got := decode[dtos.DownloadOptionsResponse](t, do(handler, http.MethodGet, path, ""))
	if got.SeedingMode != domain.DontSeed || got.SeedRatio != 1.5 || got.SeedDays != 7 {
		t.Errorf("saved = %+v", got)
	}

	for _, bad := range []string{
		`{"blockedFilesEnabled":true,"blockedPatterns":[],"metadataTimeoutMinutes":5,"stalledLimitMinutes":360,"seedingMode":"SOMETIMES","seedRatio":2,"seedDays":14}`,
		`{"blockedFilesEnabled":true,"blockedPatterns":[],"metadataTimeoutMinutes":5,"stalledLimitMinutes":360,"seedingMode":"DONT_SEED","seedRatio":101,"seedDays":14}`,
	} {
		if rec := do(handler, http.MethodPut, path, bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("PUT %s = %d, want 422", bad, rec.Code)
		}
	}
}

// Seed acquisition #22.
func TestAFailedImportIsBlocklistedDeletedAndTheNextReleaseGrabbed(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName, otherName)

	f.app.Deliver(t, events.ImportFailed{Download: id, Reason: "Couldn't tell which episode it is"})

	hash := magnetHash(acceptedName)
	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v, want the torrent with its data", f.qbit.Deletions())
	}
	entry := f.assertBlocklisted(t, domain.BlocklistImportFailed, nil)
	if entry.InfoHash != hash {
		t.Errorf("blocklist entry = %+v", entry)
	}
	grabbed := waitFor[events.ReleaseGrabbed](t, f, 2)
	next := grabbed[1]
	if next.Release != otherName {
		t.Errorf("next grab = %+v, want %s", next, otherName)
	}
	f.assertRejected(t, domain.RejectImportFailed, &id, &next.Download)
	if d := f.download(t, id); d.State != domain.DownloadStateImportFailed || d.RemovedAt == nil {
		t.Errorf("download = %+v, want IMPORT_FAILED and removed", d)
	}

	f.app.Deliver(t, events.ImportFailed{Download: id, Reason: "again"})
	if n := len(f.qbit.Deletions()); n != 1 {
		t.Errorf("%d deletions after a second ImportFailed, want 1", n)
	}
}

func manualImport(id domain.DownloadID) events.ImportFailed {
	return events.ImportFailed{Download: id, Reason: "Couldn't tell which episode Extras.mkv is", Manual: true}
}

// Seed acquisition #38.
func TestAManualImportKeepsTheTorrentAndGrabsNothing(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName, otherName)
	hash := magnetHash(acceptedName)

	f.app.Deliver(t, manualImport(id))
	f.app.Deliver(t, manualImport(id))

	if d := f.download(t, id); d.State != domain.DownloadStateImportPendingUser || d.RemovedAt != nil {
		t.Errorf("download = %+v, want IMPORT_PENDING_USER and still in qBittorrent", d)
	}
	if len(f.qbit.Deletions()) != 0 {
		t.Errorf("deletions = %+v, want the torrent and its data kept", f.qbit.Deletions())
	}
	if entries := f.blocklist(t); len(entries) != 0 {
		t.Errorf("blocklist = %+v, want nothing", entries)
	}
	if n := len(f.app.Events[events.ReleaseRejected]()); n != 0 {
		t.Errorf("%d ReleaseRejected, want none", n)
	}
	if n := len(f.app.Events[events.ReleaseGrabbed]()); n != 1 {
		t.Errorf("%d ReleaseGrabbed, want only the first grab", n)
	}

	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Ratio = globalRatio })
	f.poll(t)
	f.checkGoals(t)
	if len(f.qbit.Deletions()) != 0 {
		t.Errorf("deletions = %+v, want the seeding goal to leave a waiting download", f.qbit.Deletions())
	}
	if v := f.downloadView(t, id); v.Live == nil || v.Live.State != domain.DownloadStateImportPendingUser {
		t.Errorf("Downloads tab live = %+v, want IMPORT_PENDING_USER", v.Live)
	}
}

// Seed acquisition #38, the queue part.
func TestAManualImportCountsAsQueuedForItsItems(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName)
	f.app.Deliver(t, manualImport(id))

	snapshot := f.finished(t, f.start(t).ID)
	for _, r := range snapshot.Releases {
		if !slices.ContainsFunc(r.Rejections, func(rej domain.Rejection) bool { return rej.Reason == domain.RejectAlreadyQueued }) {
			t.Errorf("%s rejected for %+v, want ALREADY_QUEUED", r.Name, r.Rejections)
		}
	}
}

// Seed acquisition #39.
func TestMappingAWaitingImportMarksItImportedAndAppliesTheSeedingMode(t *testing.T) {
	f := newSearchFixture(t)
	f.setSeeding(t, domain.DontSeed)
	id := f.completedDownload(t, acceptedName)
	f.app.Deliver(t, manualImport(id))

	f.app.Deliver(t, imported(id))

	want := []fakes.Deletion{{Hash: magnetHash(acceptedName), DeleteFiles: true}}
	if !slices.Equal(f.qbit.Deletions(), want) {
		t.Errorf("deletions = %+v, want %+v", f.qbit.Deletions(), want)
	}
	if d := f.download(t, id); d.State != domain.DownloadStateImported || d.RemovedAt == nil {
		t.Errorf("download = %+v, want IMPORTED and removed", d)
	}
}

// Seed acquisition #40.
func TestRemovingAWaitingImportBlocklistsDeletesAndGrabsTheNext(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName, otherName)
	f.app.Deliver(t, manualImport(id))
	removed := events.ImportRemoved{Download: id, Title: f.title.ID, ReleaseName: acceptedName}

	f.app.Deliver(t, removed)

	hash := magnetHash(acceptedName)
	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v, want the torrent with its data", f.qbit.Deletions())
	}
	if entry := f.assertBlocklisted(t, domain.BlocklistImportFailed, nil); entry.InfoHash != hash {
		t.Errorf("blocklist entry = %+v", entry)
	}
	next := waitFor[events.ReleaseGrabbed](t, f, 2)[1]
	if next.Release != otherName {
		t.Errorf("next grab = %+v, want %s", next, otherName)
	}
	f.assertRejected(t, domain.RejectImportFailed, &id, &next.Download)
	if d := f.download(t, id); d.State != domain.DownloadStateImportFailed || d.RemovedAt == nil {
		t.Errorf("download = %+v, want IMPORT_FAILED and removed", d)
	}

	f.app.Deliver(t, removed)
	if n := len(f.qbit.Deletions()); n != 1 {
		t.Errorf("%d deletions after a second ImportRemoved, want 1", n)
	}
	if n := len(f.blocklist(t)); n != 1 {
		t.Errorf("%d blocklist rows after a second ImportRemoved, want 1", n)
	}
}

func TestRemovingAnImportedDownloadLeavesItAlone(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName, otherName)
	f.app.Deliver(t, imported(id))

	f.app.Deliver(t, events.ImportRemoved{Download: id, Title: f.title.ID, ReleaseName: acceptedName})

	if len(f.qbit.Deletions()) != 0 {
		t.Errorf("deletions = %+v, want the imported torrent kept", f.qbit.Deletions())
	}
	if d := f.download(t, id); d.State != domain.DownloadStateImported || d.RemovedAt != nil {
		t.Errorf("download = %+v, want IMPORTED", d)
	}
}

// downloadDisk is qBittorrent's save path, seen unmapped, and the paths deleted under it.
type downloadDisk struct {
	savePath string
	removed  []string
}

func (d *downloadDisk) SavePath(context.Context) (string, error) { return d.savePath, nil }

func (d *downloadDisk) LocalPath(_ context.Context, p string) (string, error) { return p, nil }

func (d *downloadDisk) RemoveAll(p string) error {
	d.removed = append(d.removed, p)
	return nil
}

func TestASingleFileTorrentIsDeletedAfterImport(t *testing.T) {
	f := newSearchFixture(t)
	f.setSeeding(t, domain.DontSeed)
	file := savePath + "/Movie.2024.mkv"

	f.app.Deliver(t, imported(f.finishedDownload(t, file)))

	if !slices.Equal(f.disk.removed, []string{file}) {
		t.Errorf("removed = %v, want the torrent's file", f.disk.removed)
	}
}

func TestAnImportThatDidntSucceedKeepsItsFolder(t *testing.T) {
	for name, failure := range map[string]events.ImportFailed{
		"retryable": {Retryable: true},
		"manual":    {Manual: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSearchFixture(t)
			f.setSeeding(t, domain.DontSeed)
			failure.Download = f.completedDownload(t, acceptedName)

			f.app.Deliver(t, failure)

			if len(f.qbit.Deletions()) != 0 || len(f.disk.removed) != 0 {
				t.Errorf("deletions = %+v, removed = %v; want the data kept for a retry", f.qbit.Deletions(), f.disk.removed)
			}
		})
	}
}

func TestTheSavePathItselfIsNotDeleted(t *testing.T) {
	f := newSearchFixture(t)
	f.setSeeding(t, domain.DontSeed)
	f.app.Deliver(t, imported(f.finishedDownload(t, savePath)))
	if len(f.disk.removed) != 0 {
		t.Errorf("removed = %v, want the save path itself left alone", f.disk.removed)
	}
}
