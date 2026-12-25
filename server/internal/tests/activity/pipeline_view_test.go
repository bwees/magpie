package activity_test

import (
	"net/http"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/providers"
)

const (
	halfway        = 0.42
	halfwayPercent = 42
	speedBps       = 12_000_000
	timeLeft       = 4 * time.Minute
	encoded        = 0.08
	encodedPercent = 8
)

func TestPipelineShowsTheLiveDownloadProgress(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})
	h.app.Publish(events.DownloadProgressed{
		Download: download, State: domain.DownloadStateDownloading, Progress: halfway, SpeedBps: speedBps, ETA: domain.Duration(timeLeft),
	})

	rows := get[[]dtos.PipelineRowResponse](t, h.serve(&admin), "/api/activity/pipeline?title="+string(title), http.StatusOK)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want 1", rows)
	}
	step := rows[0].Steps.Download
	if step.State != domain.StepRunning || step.Release != releaseName || step.Phase != string(domain.DownloadStateDownloading) {
		t.Errorf("download step = %+v, want RUNNING DOWNLOADING with the release", step)
	}
	if step.Percent == nil || *step.Percent != halfwayPercent || step.SpeedBps == nil || *step.SpeedBps != speedBps ||
		step.SecondsLeft == nil || *step.SecondsLeft != int(timeLeft.Seconds()) {
		t.Errorf("row = %+v, want 42%% at 12 MB/s with 4 min left", rows[0])
	}

	h.deliver(events.DownloadRemoved{Download: download, Title: title})
	if got := h.row(title); got.Steps.Download.State != domain.StepNone {
		t.Errorf("download step after removal = %+v, want NONE", got.Steps.Download)
	}
}

// HA05: the transcode step names its phase, so a new percent under a new phase is not read as a restart.
func TestPipelineNamesTheTranscodePhase(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := availableMovie(h, title)
	job, agent := domain.NewID[domain.JobID](), domain.NewID[domain.AgentID]()
	h.deliver(events.JobQueued{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Title: title})
	h.deliver(events.JobStarted{Job: job, Kind: domain.JobKindTranscode, MediaFile: file, Agent: agent})
	h.app.Publish(events.JobProgressed{Job: job, MediaFile: file, Stage: domain.JobStateUploading, Progress: encoded})

	rows, err := h.service.Pipeline(t.Context(), admin, title)
	if err != nil {
		t.Fatal(err)
	}
	step := rows[0].Steps.Transcode
	if step.State != domain.StepRunning || step.Phase != string(domain.JobStateUploading) || step.Agent == nil || *step.Agent != agent {
		t.Errorf("transcode step = %+v, want RUNNING UPLOADING on the agent", step)
	}
	if step.Percent == nil || *step.Percent != encodedPercent {
		t.Errorf("transcode percent = %v, want 8", step.Percent)
	}

	h.deliver(events.FileTranscoded{MediaFile: file, OldSize: oldSize, NewSize: newSize})
	if got := h.row(title).Steps.Transcode; got.State != domain.StepDone || got.At == nil {
		t.Errorf("transcode step = %+v, want DONE with a time", got)
	}
}

func TestLiveProgressForgetsAWhisperJobThatFinishesOrFails(t *testing.T) {
	h := newHarness(t)
	live := h.app.Get[*providers.LiveProgress]()
	job, file := domain.NewID[domain.JobID](), domain.NewID[domain.MediaFileID]()
	for _, end := range []domain.Message{
		events.WhisperCompleted{Job: job, MediaFile: file},
		events.JobFailed{Job: job, Kind: domain.JobKindWhisper, MediaFile: file, Reason: leaseExpired},
	} {
		h.app.Publish(events.JobProgressed{Job: job, MediaFile: file, Progress: encoded})
		if len(live.Jobs) != 1 {
			t.Fatalf("jobs = %+v, want the running one", live.Jobs)
		}

		h.deliver(end)

		if len(live.Jobs) != 0 {
			t.Errorf("jobs after %s = %+v, want none", end.Type(), live.Jobs)
		}
	}
}

func TestRequestersDoNotSeeReleaseNamesInSteps(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	movieWithFile(h, title)
	rows := get[[]dtos.PipelineRowResponse](t, h.serve(requesterOf(h, title)), "/api/activity/pipeline?title="+string(title), http.StatusOK)
	if len(rows) != 1 || rows[0].Steps.Download.Release != "" || rows[0].Steps.Download.State != domain.StepDone {
		t.Errorf("rows = %+v, want the done download step without its release", rows)
	}
}

func TestPipelineRequestsQueryReturnsEachRequestsStage(t *testing.T) {
	h := newHarness(t)
	first, second := [2]int{1, 1}, [2]int{2, 1}
	title, episodes := h.wantedSeries(first, second)
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Episodes: episodes[1:], Release: releaseName})
	user := domain.NewID[domain.UserID]()
	seasonTwo := domain.Request{
		ID: domain.NewID[domain.RequestID](), User: user, Kind: domain.MediaKindSeries, Title: &title, Scope: domain.ScopeSeasons,
		Seasons: []int{second[0]}, Status: domain.StatusProcessing,
	}
	allSeasons := domain.Request{
		ID: domain.NewID[domain.RequestID](), User: user, Kind: domain.MediaKindSeries, Title: &title, Scope: domain.ScopeAllSeasons,
		Status: domain.StatusProcessing,
	}
	h.requests.PutRequest(seasonTwo)
	h.requests.PutRequest(allSeasons)

	me := h.serve(&domain.Principal{User: user})
	rows := get[[]dtos.PipelineRowResponse](t, me,
		"/api/activity/pipeline?requests="+string(allSeasons.ID)+"&requests="+string(seasonTwo.ID), http.StatusOK)
	if len(rows) != 2 || *rows[0].RequestID != allSeasons.ID || rows[0].Stage != domain.StageRequested ||
		*rows[1].RequestID != seasonTwo.ID || rows[1].Stage != domain.StageDownloading {
		t.Errorf("rows = %+v, want all seasons REQUESTED then season 2 DOWNLOADING", rows)
	}
	get[any](t, me, "/api/activity/pipeline?requests="+string(seasonTwo.ID)+"&active=true", http.StatusUnprocessableEntity)
	stranger := h.serve(&domain.Principal{User: domain.NewID[domain.UserID]()})
	if hidden := get[[]dtos.PipelineRowResponse](t, stranger, "/api/activity/pipeline?requests="+string(seasonTwo.ID), http.StatusOK); len(hidden) != 0 {
		t.Errorf("stranger's rows = %+v, want none", hidden)
	}
}
