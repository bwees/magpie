package flows_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"
)

const (
	blockedTmdb     = domain.TmdbID(2002)
	blockedName     = "Blocked Flow"
	blockedRelease  = "Blocked.Flow.2024.1080p.WEB-DL.DDP5.1.H.264-BAD"
	fallbackRelease = "Blocked.Flow.2024.1080p.WEB-DL.DDP5.1.H.264-GRP"
	archiveFile     = "Blocked.Flow.part1.rar"
	installerFile   = "extras/setup.exe"
)

// everyImport lists Library's imports in every status.
var everyImport = "/api/library/imports?status=" + strings.Join([]string{
	string(domain.ImportPending), string(domain.LibraryImportImported), string(domain.ImportFailed),
	string(domain.ImportManual), string(domain.ImportRemoved),
}, "&status=")

// blockedFlow is an admin's request for a movie whose best release hides a blocked file behind a cached
// fallback.
type blockedFlow struct {
	*stack
	blocked, fallback domain.TorznabItem
}

func newBlockedFlow(t *testing.T) *blockedFlow {
	t.Helper()
	f := &blockedFlow{
		stack: newStack(t),
	}
	f.blocked, f.fallback = f.release(blockedRelease, topSeeders), f.release(fallbackRelease, releaseSeeders)
	f.movieOnTMDB(blockedTmdb, blockedName, movieYear)
	f.answer(f.blocked, f.fallback)
	f.request(f.admin, blockedTmdb)
	return f
}

// rejectedAlone lists what is wrong if the blocked release wasn't rejected for file, replaced by the
// fallback and kept away from every other context.
func (f *blockedFlow) rejectedAlone(grab events.ReleaseGrabbed, file string) []string {
	f.t.Helper()
	var problems []string
	rejected := f.published(func(e events.ReleaseRejected) bool { return e.Release == blockedRelease })
	fallback := f.published(func(e events.ReleaseGrabbed) bool { return e.Release == fallbackRelease })
	switch {
	case len(rejected) != 1 || len(fallback) != 1:
		problems = append(problems, fmt.Sprintf("rejected %+v, fallback grabbed %+v; want one of each", rejected, fallback))
	case rejected[0].Reason != domain.RejectBlockedFile || rejected[0].BlockedFile == nil ||
		!strings.HasSuffix(*rejected[0].BlockedFile, file) || rejected[0].Next == nil || *rejected[0].Next != fallback[0].Download:
		problems = append(problems, fmt.Sprintf("rejected = %+v, want BLOCKED_FILE %s with the fallback as next", rejected[0], file))
	}
	if !slices.Contains(f.qbit.Deletions(), fakes.Deletion{Hash: hashOf(f.blocked), DeleteFiles: true}) {
		problems = append(problems, fmt.Sprintf("qBittorrent deletions = %+v, want the blocked torrent with its data", f.qbit.Deletions()))
	}
	entries := f.admin.Get[[]dtos.BlocklistEntryResponse](blocklistPath, nil)
	if !slices.ContainsFunc(entries, func(e dtos.BlocklistEntryResponse) bool {
		return e.ReleaseName == blockedRelease && e.Reason == domain.BlocklistBlockedFile
	}) {
		problems = append(problems, fmt.Sprintf("blocklist = %+v, want the blocked release", entries))
	}
	completed := f.published(func(e events.DownloadCompleted) bool { return e.Download == grab.Download })
	if len(completed) != 0 {
		problems = append(problems, fmt.Sprintf("the rejected download completed: %+v", completed))
	}
	if imports := f.admin.Get[[]dtos.ImportResponse](everyImport, nil); len(imports) != 0 {
		problems = append(problems, fmt.Sprintf("Library saw imports %+v, want none", imports))
	}
	if n := len(f.Events[events.FileImported]()) + len(f.Events[events.ImportFailed]()); n != 0 {
		problems = append(problems, fmt.Sprintf("Library published %d import events, want none", n))
	}
	return problems
}

// Flow 2: the best release's magnet lists a .rar once its metadata arrives, so Acquisition drops it,
// blocklists it and grabs the next cached release without searching again.
func TestBlockedFileInMetadataGrabsTheNextCachedRelease(t *testing.T) {
	f := newBlockedFlow(t)
	grab := f.grabbed(f.blocked)

	f.receiveMetadata(f.blocked, torrentFiles(f.blocked, archiveFile, videoOf(f.blocked))...)
	f.poll()

	rejected := func() []string { return f.rejectedAlone(grab, archiveFile) }
	f.settles("the blocked release", rejected)
	if searches := f.Events[events.SearchStarted](); len(searches) != 1 {
		t.Errorf("%d searches started, want only the request's", len(searches))
	}

	f.repeat[services.CheckDownload]()
	f.settles("the blocked release after its jobs ran again", rejected)
}

// With no cached release to fall back to, the rejected download leaves Live now and the fresh search finds
// nothing it may grab.
func TestABlockedReleaseWithoutAFallbackStopsDownloading(t *testing.T) {
	s := newStack(t)
	blocked := s.release(blockedRelease, topSeeders)
	s.movieOnTMDB(blockedTmdb, blockedName, movieYear)
	s.answer(blocked)
	s.request(s.admin, blockedTmdb)
	title := s.titleAdded(blockedTmdb)
	grab := s.grabbed(blocked)

	s.receiveMetadata(blocked, torrentFiles(blocked, archiveFile, videoOf(blocked))...)
	s.poll()

	stopped := func() []string {
		var problems []string
		rejected := s.published(func(e events.ReleaseRejected) bool { return e.Release == blockedRelease })
		if len(rejected) != 1 || rejected[0].Download == nil || *rejected[0].Download != grab.Download || rejected[0].Next != nil {
			problems = append(problems, fmt.Sprintf("rejected = %+v, want the grabbed download and no fallback", rejected))
		}
		rows := s.admin.Get[[]dtos.PipelineRowResponse](pipelinePath+titleQuery+string(title), nil)
		if len(rows) != 1 || rows[0].Stage != domain.StageSearching || !rows[0].Failed || rows[0].DownloadID != nil {
			problems = append(problems, fmt.Sprintf("pipeline = %+v, want one failed SEARCHING row without a download", rows))
		}
		active := s.admin.Get[[]dtos.PipelineRowResponse](pipelinePath+activeQuery, nil)
		if slices.ContainsFunc(active, func(r dtos.PipelineRowResponse) bool { return r.TitleID == title }) {
			problems = append(problems, fmt.Sprintf("Live now = %+v, want the title gone", active))
		}
		return problems
	}
	s.settles("the blocked release without a fallback", stopped)

	s.repeat[services.CheckDownload]()
	s.settles("the blocked release without a fallback after its jobs ran again", stopped)
}

// Flow 2's backstop: the metadata looked clean, but the finished torrent holds an installer, so
// Acquisition rejects it at completion instead of handing it to Library.
func TestBlockedFileAtCompletionGrabsTheNextCachedRelease(t *testing.T) {
	f := newBlockedFlow(t)
	grab := f.startDownload(f.blocked, videoOf(f.blocked))

	f.receiveMetadata(f.blocked, torrentFiles(f.blocked, videoOf(f.blocked), installerFile)...)
	f.finishTorrent(f.blocked, h264Movie(), videoOf(f.blocked), installerFile)
	f.poll()

	rejected := func() []string { return f.rejectedAlone(grab, installerFile) }
	f.settles("the blocked release", rejected)

	f.repeat[services.CheckDownload]()
	f.settles("the blocked release after its jobs ran again", rejected)
}
