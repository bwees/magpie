package activity_test

import (
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/services"
)

const leaseExpired = "lease expired"

func TestARetriedTranscodeGoesBackToQueuedUntilItsNextAttemptStarts(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := availableMovie(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(events.JobQueued{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Title: title})
	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Attempt: 1})

	h.deliver(events.JobFailed{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Reason: leaseExpired})

	if step := h.row(title).Steps.Transcode; step.State != domain.StepQueued || step.Job != nil {
		t.Errorf("transcode step = %+v, want QUEUED", step)
	}
	if rows := h.active(); len(rows) != 0 {
		t.Errorf("active rows = %+v, want none while the job waits", rows)
	}

	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Attempt: 2})

	if step := h.row(title).Steps.Transcode; step.State != domain.StepRunning || step.Job == nil || *step.Job != job {
		t.Errorf("transcode step = %+v, want RUNNING with job %s", step, job)
	}
}

func TestACancelledTranscodeClearsItsStep(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := availableMovie(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(events.JobQueued{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Title: title})
	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Attempt: 1})

	h.deliver(events.JobCancelled{Job: job, MediaFile: file, Reason: "cancelled"})

	if step := h.row(title).Steps.Transcode; step.State != domain.StepNone {
		t.Errorf("transcode step = %+v, want NONE", step)
	}
	if rows := h.active(); len(rows) != 0 {
		t.Errorf("active rows = %+v, want none", rows)
	}
}

func TestWhisperFailuresLeaveTheTranscodeStepAlone(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := availableMovie(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindWhisper, MediaFile: file})

	h.deliver(events.JobFailed{Job: job, Kind: domain.JobKindWhisper, MediaFile: file, Reason: leaseExpired})

	if step := h.row(title).Steps.Transcode; step.State != domain.StepNone {
		t.Errorf("transcode step = %+v, want NONE", step)
	}
}

func TestARejectedDownloadLeavesTheDownloadingStage(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})

	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectMetadataTimeout, Download: &download})

	row := h.row(title)
	assertStage(t, row, domain.StageRequested, false, services.RejectedNote(domain.RejectMetadataTimeout))
	if row.Download != nil {
		t.Errorf("download = %s, want none after the rejection", *row.Download)
	}
	if rows := h.active(); len(rows) != 0 {
		t.Errorf("active rows = %+v, want none", rows)
	}
}

func TestARemovedDownloadLeavesTheDownloadingStage(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})

	h.deliver(events.DownloadRemoved{Download: download, Title: title})

	row := h.row(title)
	assertStage(t, row, domain.StageRequested, false, "")
	if row.Download != nil {
		t.Errorf("download = %s, want none after the removal", *row.Download)
	}
}

func TestAFailedDownloadLeavesItsFallbackDownloading(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 1}, [2]int{1, 2})
	stalled, fallback := domain.NewID[domain.DownloadID](), domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(events.ReleaseGrabbed{Download: stalled, Title: title, Episodes: episodes, Release: releaseName})
	h.deliver(events.ReleaseGrabbed{Download: fallback, Title: title, Episodes: episodes[:1], Release: releaseName})

	h.deliver(events.DownloadFailed{Download: stalled, Title: title, Reason: "stalled"})

	rows := h.pipeline(title)
	if rows[0].Stage != domain.StageDownloading || rows[0].Failed || rows[0].Download == nil || *rows[0].Download != fallback {
		t.Errorf("first episode = %+v, want downloading the fallback", rows[0])
	}
	assertStage(t, rows[1], domain.StageDownloading, true, "stalled")
}

func TestARejectedUpgradeIsAvailableAgain(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	availableMovie(h, title)
	upgrade := domain.NewID[domain.DownloadID]()
	h.deliver(events.ReleaseGrabbed{Download: upgrade, Title: title, Release: releaseName})

	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectStalled, Download: &upgrade})

	assertStage(t, h.row(title), domain.StageAvailable, false, "")
}

// The fallback is grabbed before the rejection is published, so its ReleaseGrabbed has already moved the
// episodes it covers.
func TestARejectionKeepsTheFallbackDownloading(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 1}, [2]int{1, 2})
	pack, fallback := domain.NewID[domain.DownloadID](), domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(events.ReleaseGrabbed{Download: pack, Title: title, Episodes: episodes, Release: releaseName})
	h.deliver(events.ReleaseGrabbed{Download: fallback, Title: title, Episodes: episodes[:1], Release: releaseName})

	h.deliver(events.ReleaseRejected{
		Title: title, Release: releaseName, Reason: domain.RejectBlockedFile, Download: &pack, Next: &fallback,
	})

	rows := h.pipeline(title)
	if rows[0].Stage != domain.StageDownloading || rows[0].Download == nil || *rows[0].Download != fallback {
		t.Errorf("first episode = %+v, want downloading the fallback", rows[0])
	}
	assertStage(t, rows[1], domain.StageRequested, false, services.RejectedNote(domain.RejectBlockedFile))
	if rows[1].Download != nil {
		t.Errorf("second episode download = %s, want none", *rows[1].Download)
	}
}

func TestARejectionBeforeAGrabOnlyNotesTheSearch(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.SearchStarted{Search: domain.NewID[domain.SearchID](), Title: title})

	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectBlockedFile})

	assertStage(t, h.row(title), domain.StageSearching, false, services.RejectedNote(domain.RejectBlockedFile))
}

func TestARejectionThatNamesNoDownloadKeepsDownloading(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	grabbedMovie(h, title)

	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectStalled})

	assertStage(t, h.row(title), domain.StageDownloading, false, services.RejectedNote(domain.RejectStalled))
}

func TestANewGrabClearsTheFailedImport(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	failed, next := domain.NewID[domain.DownloadID](), domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: failed, Title: title, Release: releaseName})
	h.deliver(events.DownloadCompleted{Download: failed, Title: title, ReleaseName: releaseName})
	h.deliver(events.ImportFailed{Download: failed, Reason: "no video file"})

	h.deliver(events.ReleaseGrabbed{Download: next, Title: title, Release: releaseName})

	if step := h.row(title).Steps.Import; step.State != domain.StepNone || step.Reason != "" {
		t.Errorf("import step = %+v, want NONE after a new grab", step)
	}
}
