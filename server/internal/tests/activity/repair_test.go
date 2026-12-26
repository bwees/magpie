package activity_test

import (
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// grabbedMovie walks a movie to a download in progress and returns the download.
func grabbedMovie(h *harness, title domain.TitleID) domain.DownloadID {
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})
	return download
}

// transcodingMovie walks an available movie to a running transcode and returns the job.
func transcodingMovie(h *harness, title domain.TitleID) domain.JobID {
	file := availableMovie(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindTranscode, MediaFile: file})
	return job
}

func TestRepairFreesRowsOfDownloadsThatLeftQBittorrent(t *testing.T) {
	h := newHarness(t)
	dropped, live := h.movie(), h.movie()
	removedAt := h.app.Now()
	h.acquisition.PutDownload(domain.Download{ID: grabbedMovie(h, dropped), Title: dropped, RemovedAt: &removedAt})
	h.acquisition.PutDownload(domain.Download{ID: grabbedMovie(h, live), Title: live})

	h.repair()

	assertStage(t, h.row(dropped), domain.StageRequested, false, "")
	if state := h.row(dropped).Steps.Download.State; state != domain.StepNone {
		t.Errorf("dropped download step = %s, want NONE", state)
	}
	if row := h.row(live); row.Stage != domain.StageDownloading || row.Download == nil {
		t.Errorf("live download row = %+v, want still downloading", row)
	}
}

func TestRepairedRowWithNothingAcceptedOpensAPipelineFailure(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	search := domain.NewID[domain.SearchID]()
	grabbedMovie(h, title)
	h.deliver(events.SearchStarted{Search: search, Title: title})
	h.deliver(events.SearchCompleted{Search: search, Title: title, Outcome: events.OutcomeNothingAccepted})

	h.repair()

	assertStage(t, h.row(title), domain.StageSearching, true, domain.DetailNoAcceptedRelease)
	assertOpenKinds(t, h.attention(), domain.AttentionPipelineFailed)
}

func TestRepairQueuesTranscodesWhoseJobLostItsAgent(t *testing.T) {
	h := newHarness(t)
	requeued, encoding, checking, cancelled := h.movie(), h.movie(), h.movie(), h.movie()
	h.putJob(transcodingMovie(h, requeued), domain.JobStateQueued)
	h.putJob(transcodingMovie(h, encoding), domain.JobStateEncoding)
	h.putJob(transcodingMovie(h, checking), domain.JobStateChecking)
	h.putJob(transcodingMovie(h, cancelled), domain.JobStateCancelled)

	h.repair()

	if state := h.row(requeued).Steps.Transcode.State; state != domain.StepQueued {
		t.Errorf("requeued job step = %s, want QUEUED", state)
	}
	for _, held := range []domain.TitleID{encoding, checking} {
		if state := h.row(held).Steps.Transcode.State; state != domain.StepRunning {
			t.Errorf("held job step = %s, want RUNNING", state)
		}
	}
	if state := h.row(cancelled).Steps.Transcode.State; state != domain.StepNone {
		t.Errorf("cancelled job step = %s, want NONE", state)
	}
	if rows := h.active(); len(rows) != 2 {
		t.Errorf("active rows = %+v, want the encoding and checking movies", rows)
	}
}

func TestAnEventAppliesAfterTheRepair(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	download := grabbedMovie(h, title)
	removedAt := h.app.Now()
	h.acquisition.PutDownload(domain.Download{ID: download, Title: title, RemovedAt: &removedAt})

	h.repair()
	h.deliver(events.DownloadCompleted{Download: download, Title: title})

	assertStage(t, h.row(title), domain.StageImporting, false, "")
}
