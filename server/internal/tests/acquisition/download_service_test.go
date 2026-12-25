package acquisition_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/app"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/config"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const (
	otherName    = "Movie.Title.2024.1080p.WEB-DL.DDP5.1.H.264-OTHER"
	thirdName    = "Movie.Title.2024.1080p.WEBRip.DDP5.1.x264-THIRD"
	downloadLink = "https://prowlarr.test/1/download?file="
	pieceBytes   = 20
)

func bencodeString(s string) string {
	return fmt.Sprintf("%d:%s", len(s), s)
}

// torrentFile bencodes a multi-file .torrent whose files sit under a root folder called name.
func torrentFile(name string, files ...string) []byte {
	var list strings.Builder
	for _, file := range files {
		list.WriteString("d" + bencodeString("length") + "i1e" + bencodeString("path") + "l")
		for _, segment := range strings.Split(file, "/") {
			list.WriteString(bencodeString(segment))
		}
		list.WriteString("ee")
	}
	info := "d" + bencodeString("files") + "l" + list.String() + "e" +
		bencodeString("name") + bencodeString(name) +
		bencodeString("piece length") + "i16384e" +
		bencodeString("pieces") + bencodeString(strings.Repeat("x", pieceBytes)) + "e"
	return []byte("d" + bencodeString("info") + info + "e")
}

func releaseNamed(t *testing.T, s providers.SearchSnapshot, name string) domain.ReleaseID {
	t.Helper()
	for _, r := range s.Releases {
		if r.Name == name {
			return r.Release
		}
	}
	t.Fatalf("no release %s in the search", name)
	return ""
}

func magnetHash(name string) string {
	return fakes.HashOf(clients.TorrentRequest{Magnet: magnet(name)})
}

func torrentHash(name string, files ...string) string {
	return fakes.HashOf(clients.TorrentRequest{Torrent: torrentFile(name, files...)})
}

func sameDownload(got, want *domain.DownloadID) bool {
	return (got == nil) == (want == nil) && (want == nil || *got == *want)
}

// Seed acquisition #7.
func TestABlockedTorrentIsNeverAddedAndTheNextReleaseIsGrabbed(t *testing.T) {
	f := newSearchFixture(t)
	clean := []string{"Movie.mkv"}
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.exe", "Movie.mkv"), f.torrentRelease(otherName, clean...))

	result := f.grab(t, s, acceptedName)

	if result.Status != domain.GrabRejected || result.BlockedFile == nil || *result.BlockedFile != "Movie.exe" || result.Next == nil {
		t.Fatalf("grab = %+v, want REJECTED for Movie.exe with a next grab", result)
	}
	if n := f.qbit.Called(fakes.QBittorrentAddTorrent); n != 1 {
		t.Errorf("AddTorrent called %d times, want once, for the next release", n)
	}
	nextHash := torrentHash(otherName, clean...)
	if !f.qbit.Running(nextHash) {
		t.Error("next release wasn't added running")
	}
	if n := f.qbit.Called(fakes.QBittorrentStart); n != 0 {
		t.Errorf("Start called %d times; a checked .torrent is added running", n)
	}
	rejected := f.assertRejected(t, domain.RejectBlockedFile, nil, result.Next)
	if rejected.BlockedFile == nil || *rejected.BlockedFile != "Movie.exe" || rejected.Release != acceptedName || rejected.InfoHash == "" {
		t.Errorf("ReleaseRejected = %+v", rejected)
	}
	entry := f.assertBlocklisted(t, domain.BlocklistBlockedFile, nil)
	if entry.InfoHash != rejected.InfoHash || entry.ReleaseName != acceptedName || entry.Indexer != "Fast" {
		t.Errorf("blocklist entry = %+v", entry)
	}
	grabbed := waitFor[events.ReleaseGrabbed](t, f, 1)[0]
	if grabbed.Download != *result.Next || grabbed.Release != otherName || grabbed.Override {
		t.Errorf("ReleaseGrabbed = %+v, want the next release", grabbed)
	}
	if d := f.download(t, *result.Next); d.State != domain.DownloadStateDownloading {
		t.Errorf("next download state = %s", d.State)
	}
}

// Seed acquisition #11, fed by a rejection.
func TestABlocklistedReleaseIsRejectedByTheNextSearch(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.exe"))
	f.grab(t, s, acceptedName)

	snapshot := f.finished(t, f.start(t).ID)
	if r := snapshot.Releases[0]; len(r.Rejections) == 0 || r.Rejections[0].Reason != domain.RejectBlocklisted {
		t.Errorf("release = %+v, want BLOCKLISTED", r)
	}
}

// Seed acquisition #8.
func TestABlockedMagnetIsDeletedWhenItsMetadataArrives(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName), release(otherName))

	result := f.grab(t, s, acceptedName)
	if result.Status != domain.GrabChecking {
		t.Fatalf("grab = %+v, want CHECKING", result)
	}
	hash := magnetHash(acceptedName)
	if added, _ := f.qbit.Added(hash); added.StopCondition != clients.StopMetadataReceived || added.Magnet == "" {
		t.Errorf("magnet added as %+v, want stopCondition=MetadataReceived", added)
	}
	f.qbit.SetFiles(hash, clients.TorrentFile{Path: "Show.S01E01.rar", Size: 1, Priority: 1})
	f.poll(t)

	if !slices.Contains(f.qbit.Deletions(), fakes.Deletion{Hash: hash, DeleteFiles: true}) {
		t.Errorf("deletions = %+v, want %s with its files", f.qbit.Deletions(), hash)
	}
	if n := f.qbit.Called(fakes.QBittorrentStart); n != 0 {
		t.Errorf("Start called %d times before the check passed", n)
	}
	f.assertBlocklisted(t, domain.BlocklistBlockedFile, nil)
	grabbed := waitFor[events.ReleaseGrabbed](t, f, 2)
	next := grabbed[1]
	rejected := f.assertRejected(t, domain.RejectBlockedFile, result.Download, &next.Download)
	if rejected.BlockedFile == nil || *rejected.BlockedFile != "Show.S01E01.rar" {
		t.Errorf("BlockedFile = %v", rejected.BlockedFile)
	}
	if d := f.download(t, *result.Download); d.State != domain.DownloadStateFailed || d.RemovedAt == nil {
		t.Errorf("rejected download = %+v, want FAILED and removed", d)
	}
}

func TestACleanMagnetStartsAfterItsCheck(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName))
	result := f.grab(t, s, acceptedName)
	hash := magnetHash(acceptedName)

	f.poll(t)
	if f.qbit.Running(hash) {
		t.Fatal("started before the metadata arrived")
	}
	f.qbit.SetFiles(hash, clients.TorrentFile{Path: "Movie.mkv", Size: 1, Priority: 1})
	f.poll(t)

	if !f.qbit.Running(hash) {
		t.Error("a clean magnet wasn't started")
	}
	if d := f.download(t, *result.Download); d.State != domain.DownloadStateDownloading {
		t.Errorf("state = %s, want DOWNLOADING", d.State)
	}
	if n := len(f.app.Events[events.ReleaseRejected]()); n != 0 {
		t.Errorf("%d rejections for a clean magnet", n)
	}
}

// Seed acquisition #9.
func TestAMetadataTimeoutDeletesAndBlocklistsFor24Hours(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName))
	result := f.grab(t, s, acceptedName)
	hash := magnetHash(acceptedName)
	f.poll(t)

	f.app.Advance(domain.DefaultMetadataTimeout - time.Second)
	f.poll(t)
	if len(f.qbit.Deletions()) != 0 {
		t.Fatal("deleted before the metadata timeout")
	}
	f.app.Advance(2 * time.Second)
	f.poll(t)

	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
		t.Errorf("deletions = %+v", f.qbit.Deletions())
	}
	expires := f.app.Now().UTC().Add(domain.TemporaryBlockFor)
	f.assertBlocklisted(t, domain.BlocklistMetadataTimeout, &expires)
	f.assertRejected(t, domain.RejectMetadataTimeout, result.Download, nil)

	searches := f.searchTasks()
	if len(searches) != 1 || searches[0].Title != f.title.ID || searches[0].Trigger != domain.TriggerAuto {
		t.Errorf("queued searches = %+v, want one AUTO search for the title", searches)
	}
}

// Seed acquisition #10.
func TestWithTheCheckOffABlockedTorrentIsAddedAndStarted(t *testing.T) {
	f := newSearchFixture(t)
	f.setOptions(t, func(o *services.DownloadOptions) { o.BlockedFilesEnabled = false })
	files := []string{"Movie.rar"}
	s := f.searched(t, f.torrentRelease(acceptedName, files...))

	result := f.grab(t, s, acceptedName)

	if result.Status != domain.GrabDownloading || !f.qbit.Running(torrentHash(acceptedName, files...)) {
		t.Errorf("grab = %+v, want it added and started", result)
	}
}

// Seed acquisition #24.
func TestAnOldQBittorrentRefusesGrabs(t *testing.T) {
	f := newSearchFixture(t)
	f.qbit.SetVersion(clients.WebAPIVersion{Major: 2, Minor: 11})
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))

	if err := f.downloads.CheckClient(context.Background()); !errors.Is(err, clients.ErrUnsupportedVersion) {
		t.Errorf("CheckClient = %v, want ErrUnsupportedVersion", err)
	}
	_, err := f.downloads.Grab(context.Background(), s.ID, releaseNamed(t, s, acceptedName), false)
	if !errors.Is(err, clients.ErrUnsupportedVersion) {
		t.Errorf("grab = %v, want ErrUnsupportedVersion", err)
	}
	if f.qbit.Called(fakes.QBittorrentAddTorrent) != 0 || f.prowlarr.Called(fakes.ProwlarrDownload) != 0 {
		t.Error("a grab was attempted")
	}
	if _, err := f.downloads.Grab(context.Background(), s.ID, releaseNamed(t, s, acceptedName), false); !errors.Is(err, clients.ErrUnsupportedVersion) {
		t.Errorf("a refused grab used up the release: %v", err)
	}
}

func finish(contentPath string) func(*clients.Torrent) {
	return func(tr *clients.Torrent) {
		tr.Progress, tr.Status, tr.ContentPath = 1, domain.TorrentUploading, contentPath
	}
}

// Seed acquisition #27.
func TestTheCompletionBackstopRejectsALateBlockedFile(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName), release(otherName))
	movie := clients.TorrentFile{Path: "Movie.mkv", Size: 1, Priority: 1}
	id := f.startedMagnet(t, s, acceptedName, movie)
	hash := magnetHash(acceptedName)

	f.qbit.SetFiles(hash, movie, clients.TorrentFile{Path: "extras/setup.exe", Size: 1, Priority: 1})
	f.qbit.Update(hash, finish("/downloads/movie"))
	f.poll(t)

	if n := len(f.app.Events[events.DownloadCompleted]()); n != 0 {
		t.Errorf("%d DownloadCompleted for a blocked download", n)
	}
	if !slices.Contains(f.qbit.Deletions(), fakes.Deletion{Hash: hash, DeleteFiles: true}) {
		t.Errorf("deletions = %+v", f.qbit.Deletions())
	}
	f.assertBlocklisted(t, domain.BlocklistBlockedFile, nil)
	next := waitFor[events.ReleaseGrabbed](t, f, 2)[1]
	rejected := f.assertRejected(t, domain.RejectBlockedFile, &id, &next.Download)
	if rejected.BlockedFile == nil || *rejected.BlockedFile != "extras/setup.exe" || next.Release != otherName {
		t.Errorf("rejected %+v, next %+v", rejected, next)
	}
	if d := f.download(t, id); d.State != domain.DownloadStateFailed {
		t.Errorf("state = %s, want FAILED", d.State)
	}
}

// Seed acquisition #21's payload, through the poll.
func TestACompletedDownloadIsPublishedOnceWithItsWantedFiles(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName))
	episode := clients.TorrentFile{Path: "S01E01.mkv", Size: 7, Priority: 1}
	id := f.startedMagnet(t, s, acceptedName, episode, clients.TorrentFile{Path: "sample.mkv", Size: 1, Priority: 0})

	f.qbit.Update(magnetHash(acceptedName), finish("/downloads/movie"))
	f.poll(t)
	f.poll(t)

	completed := waitFor[events.DownloadCompleted](t, f, 1)
	time.Sleep(quietPeriod)
	if n := len(f.app.Events[events.DownloadCompleted]()); n != 1 {
		t.Fatalf("%d DownloadCompleted, want exactly one", n)
	}
	got := completed[0]
	wantFiles := []events.DownloadFile{{Path: "S01E01.mkv", Size: 7}}
	if got.Download != id || got.ContentPath != "/downloads/movie" || !slices.Equal(got.Files, wantFiles) || got.SeedingMode != domain.SeedUntilGoals {
		t.Errorf("DownloadCompleted = %+v", got)
	}
	if d := f.download(t, id); d.State != domain.DownloadStateCompleted || d.CompletedAt == nil {
		t.Errorf("download = %+v, want COMPLETED", d)
	}
}

// Seed acquisition #28.
func TestAStalledDownloadFailsAfterTheLimit(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"), f.torrentRelease(otherName, "Movie.mkv"))
	result := f.grab(t, s, acceptedName)
	hash := torrentHash(acceptedName, "Movie.mkv")
	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Progress, tr.Status = 0.4, domain.TorrentStalledDL })
	f.poll(t)

	f.app.Advance(domain.DefaultStalledLimit + time.Minute)
	f.poll(t)

	failed := waitFor[events.DownloadFailed](t, f, 1)[0]
	if failed.Download != *result.Download || failed.Title != f.title.ID || failed.Reason == "" {
		t.Errorf("DownloadFailed = %+v", failed)
	}
	expires := f.app.Now().UTC().Add(domain.TemporaryBlockFor)
	f.assertBlocklisted(t, domain.BlocklistStalled, &expires)
	next := waitFor[events.ReleaseGrabbed](t, f, 2)[1]
	f.assertRejected(t, domain.RejectStalled, result.Download, &next.Download)
	if !slices.Contains(f.qbit.Deletions(), fakes.Deletion{Hash: hash, DeleteFiles: true}) {
		t.Errorf("deletions = %+v", f.qbit.Deletions())
	}
}

func TestALongerStalledLimitLeavesTheDownloadAlone(t *testing.T) {
	const longerLimit, stall = 12 * time.Hour, 7 * time.Hour
	f := newSearchFixture(t)
	f.setOptions(t, func(o *services.DownloadOptions) { o.StalledLimit = settings.Duration(longerLimit) })
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))
	f.grab(t, s, acceptedName)
	f.poll(t)

	f.app.Advance(stall)
	f.poll(t)

	if len(f.qbit.Deletions()) != 0 || len(f.app.Events[events.DownloadFailed]()) != 0 {
		t.Errorf("a %s stall under a %s limit was dropped", stall, longerLimit)
	}
}

// Seed acquisition #51.
func TestTheStallClockSurvivesARestart(t *testing.T) {
	const beforeRestart = 5 * time.Hour
	f := newSearchFixture(t)
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))
	f.grab(t, s, acceptedName)
	f.qbit.Update(torrentHash(acceptedName, "Movie.mkv"), func(tr *clients.Torrent) { tr.Progress, tr.Status = 0.4, domain.TorrentStalledDL })
	f.poll(t)
	f.app.Advance(beforeRestart)
	f.poll(t)

	build := func(config.Config) gusset.App {
		return gusset.App{Modules: []gusset.Module{app.Storage, {Name: "test", Layers: gusset.Layers{
			"test": slices.Concat(logic, f.outside(), []any{services.NewBase}),
		}}}}
	}
	restarted := gussettest.New(t, build, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		*c = f.app.Get[config.Config]()
	}})
	restarted.Advance(beforeRestart) // its clock starts again
	restarted.Advance(domain.DefaultStalledLimit - beforeRestart + time.Minute)

	if n := len(restarted.Events[events.DownloadFailed]()); n != 1 {
		t.Errorf("%d DownloadFailed, want the stall counted from before the restart", n)
	}
}

// Seed acquisition #51, second case.
func TestTimeQueuedInQBittorrentCountsTowardNoTimeout(t *testing.T) {
	queued := func(tr *clients.Torrent) { tr.Status = domain.TorrentQueuedDL }
	t.Run("metadata", func(t *testing.T) {
		f := newSearchFixture(t)
		s := f.searched(t, release(acceptedName))
		f.grab(t, s, acceptedName)
		hash := magnetHash(acceptedName)
		f.qbit.Update(hash, queued)
		f.poll(t)
		f.app.Advance(2 * domain.DefaultMetadataTimeout)
		f.poll(t)
		if len(f.qbit.Deletions()) != 0 {
			t.Fatal("a magnet qBittorrent kept queued hit the metadata timeout")
		}

		f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Status = domain.TorrentMetaDL })
		f.app.Advance(domain.DefaultMetadataTimeout + time.Second)
		f.poll(t)
		if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: hash, DeleteFiles: true}}) {
			t.Errorf("deletions = %+v, want the timeout once qBittorrent fetched it", f.qbit.Deletions())
		}
	})
	t.Run("stall", func(t *testing.T) {
		f := newSearchFixture(t)
		s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))
		f.grab(t, s, acceptedName)
		f.qbit.Update(torrentHash(acceptedName, "Movie.mkv"), queued)
		f.poll(t)
		f.app.Advance(domain.DefaultStalledLimit + time.Minute)
		f.poll(t)
		if len(f.qbit.Deletions()) != 0 || len(f.app.Events[events.DownloadFailed]()) != 0 {
			t.Error("a download qBittorrent kept queued was dropped as stalled")
		}
	})
}

func TestAnErroredDownloadFailsAndIsBlocklistedPermanently(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))
	result := f.grab(t, s, acceptedName)
	f.qbit.Update(torrentHash(acceptedName, "Movie.mkv"), func(tr *clients.Torrent) { tr.Status = domain.TorrentMissingFiles })

	f.poll(t)

	failed := waitFor[events.DownloadFailed](t, f, 1)[0]
	if failed.Download != *result.Download {
		t.Errorf("DownloadFailed = %+v", failed)
	}
	f.assertBlocklisted(t, domain.BlocklistDownloadFailed, nil)
	f.assertRejected(t, domain.RejectDownloadFailed, result.Download, nil)
}

func TestProgressIsEmittedOnlyWhenItChanges(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, f.torrentRelease(acceptedName, "Movie.mkv"))
	result := f.grab(t, s, acceptedName)
	hash := torrentHash(acceptedName, "Movie.mkv")
	f.qbit.Update(hash, func(tr *clients.Torrent) {
		tr.Progress, tr.DownloadBps, tr.UploadBps, tr.Status = 0.25, 1<<20, 1<<18, domain.TorrentDownloading
	})

	f.poll(t)
	f.poll(t)
	f.qbit.Update(hash, func(tr *clients.Torrent) { tr.Progress = 0.5 })
	f.poll(t)

	progress := waitFor[events.DownloadProgressed](t, f, 2)
	time.Sleep(quietPeriod)
	if n := len(f.app.Events[events.DownloadProgressed]()); n != 2 {
		t.Errorf("%d DownloadProgressed, want 2", n)
	}
	last := progress[1]
	if last.Download != *result.Download || last.Progress != 0.5 || last.UploadBps != 1<<18 || last.State != domain.DownloadStateDownloading {
		t.Errorf("DownloadProgressed = %+v", last)
	}
	views, err := f.downloads.Downloads(context.Background())
	if err != nil || len(views) != 1 || views[0].Live == nil || views[0].Live.Progress != 0.5 || views[0].TitleName != f.title.Name {
		t.Errorf("downloads = %+v, %v", views, err)
	}
}

func TestPollPaceFollowsActiveDownloads(t *testing.T) {
	f := newSearchFixture(t)
	ctx := context.Background()
	if pace, err := f.downloads.PollTimes(ctx); err != nil || pace != "@every 15s" {
		t.Errorf("idle pace = %s, %v", pace, err)
	}
	s := f.searched(t, release(acceptedName))
	f.grab(t, s, acceptedName)
	if pace, err := f.downloads.PollTimes(ctx); err != nil || pace != "@every 2s" {
		t.Errorf("active pace = %s, %v", pace, err)
	}
	f.app.Advance(domain.ActivePollInterval)
	if n := f.qbit.Called(fakes.QBittorrentSync); n != 1 {
		t.Errorf("%d polls after %s, want one", n, domain.ActivePollInterval)
	}
}

func TestRemovingADownloadDeletesItWithoutBlocklisting(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName))
	result := f.grab(t, s, acceptedName)

	if _, err := f.downloads.Remove(context.Background(), *result.Download, true); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(f.qbit.Deletions(), []fakes.Deletion{{Hash: magnetHash(acceptedName), DeleteFiles: true}}) {
		t.Errorf("deletions = %+v", f.qbit.Deletions())
	}
	if d := f.download(t, *result.Download); d.State != domain.DownloadStateRemoved || d.RemovedAt == nil {
		t.Errorf("download = %+v, want REMOVED", d)
	}
	if len(f.blocklist(t)) != 0 {
		t.Error("removing a download blocklisted it")
	}
	views, err := f.downloads.Downloads(context.Background())
	if err != nil || len(views) != 0 {
		t.Errorf("downloads after removal = %+v, %v", views, err)
	}
}

func TestATorrentRemovedInQBittorrentIsMarkedRemoved(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName))
	result := f.grab(t, s, acceptedName)
	if err := f.qbit.Delete(context.Background(), false, magnetHash(acceptedName)); err != nil {
		t.Fatal(err)
	}

	f.app.Advance(2 * time.Minute)
	f.poll(t)

	if d := f.download(t, *result.Download); d.State != domain.DownloadStateRemoved {
		t.Errorf("state = %s, want REMOVED", d.State)
	}
}

func TestQueuedDownloadsFeedTheQueueSpec(t *testing.T) {
	f := newSearchFixture(t)
	s := f.searched(t, release(acceptedName), release(thirdName))
	f.grab(t, s, acceptedName)

	snapshot := f.finished(t, f.start(t).ID)
	for _, r := range snapshot.Releases {
		reasons := []domain.RejectionReason{}
		for _, rejection := range r.Rejections {
			reasons = append(reasons, rejection.Reason)
		}
		if !slices.Contains(reasons, domain.RejectAlreadyQueued) {
			t.Errorf("%s rejected for %v, want ALREADY_QUEUED", r.Name, reasons)
		}
	}
}

func TestDownloadOptionsValidate(t *testing.T) {
	valid := services.DownloadOptions{
		BlockedFilesEnabled: true,
		BlockedPatterns:     []string{"*.exe", "regex:^setup\\."},
		MetadataTimeout:     settings.Duration(domain.DefaultMetadataTimeout),
		StalledLimit:        settings.Duration(domain.DefaultStalledLimit),
	}
	if err := valid.Validate(); err != nil {
		t.Errorf("valid options = %v", err)
	}
	for name, change := range map[string]func(*services.DownloadOptions){
		"bad regex":             func(o *services.DownloadOptions) { o.BlockedPatterns = []string{"regex:("} },
		"folder glob":           func(o *services.DownloadOptions) { o.BlockedPatterns = []string{"extras/*.exe"} },
		"metadata timeout low":  func(o *services.DownloadOptions) { o.MetadataTimeout = settings.Duration(time.Second) },
		"metadata timeout high": func(o *services.DownloadOptions) { o.MetadataTimeout = settings.Duration(2 * time.Hour) },
		"stalled limit low":     func(o *services.DownloadOptions) { o.StalledLimit = settings.Duration(time.Minute) },
		"stalled limit high":    func(o *services.DownloadOptions) { o.StalledLimit = settings.Duration(73 * time.Hour) },
	} {
		o := valid
		change(&o)
		if err := o.Validate(); !errors.Is(err, services.ErrInvalidDownloadOptions) {
			t.Errorf("%s = %v, want ErrInvalidDownloadOptions", name, err)
		}
	}
}
