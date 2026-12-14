package activity

import (
	"net/http"
	"testing"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/bus"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"
)

const (
	halfway        = 0.42
	halfwayPercent = 42
	speedBps       = 12_000_000
	timeLeft       = 4 * time.Minute
	encoded        = 0.08
	encodedPercent = 8
)

func (h *harness) withLive() *LiveProgress {
	live := newLiveProgress()
	h.service.live = live
	return live
}

func TestPipelineShowsTheLiveDownloadProgress(t *testing.T) {
	h := newHarness(t)
	live := h.withLive()
	title := h.movie()
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(acquisitionapi.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})
	live.observe(bus.EventOf(acquisitionapi.DownloadProgressed{
		Download: download, State: acquisitionapi.StateDownloading, Progress: halfway, SpeedBps: speedBps, ETA: timeLeft,
	}))

	rows := get[[]PipelineRowResponse](t, h.serve(&admin), "/api/activity/pipeline?title="+string(title), http.StatusOK)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want 1", rows)
	}
	step := rows[0].Steps.Download
	if step.State != string(api.StepRunning) || step.Release != releaseName || step.Phase != string(acquisitionapi.StateDownloading) {
		t.Errorf("download step = %+v, want RUNNING DOWNLOADING with the release", step)
	}
	if step.Percent == nil || *step.Percent != halfwayPercent || step.SpeedBps == nil || *step.SpeedBps != speedBps ||
		step.SecondsLeft == nil || *step.SecondsLeft != int(timeLeft.Seconds()) {
		t.Errorf("row = %+v, want 42%% at 12 MB/s with 4 min left", rows[0])
	}

	live.observe(bus.EventOf(acquisitionapi.DownloadRemoved{Download: download, Title: title}))
	h.deliver(acquisitionapi.DownloadRemoved{Download: download, Title: title})
	if got := h.row(title); got.Steps.Download.State != api.StepNone {
		t.Errorf("download step after removal = %+v, want NONE", got.Steps.Download)
	}
}

// HA05: the transcode step names its phase, so a new percent under a new phase is not read as a restart.
func TestPipelineNamesTheTranscodePhase(t *testing.T) {
	h := newHarness(t)
	live := h.withLive()
	title := h.movie()
	file := availableMovie(h, title)
	job, agent := domain.NewID[domain.JobID](), domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.JobQueued{Job: job, Kind: transcodeapi.JobKindTranscode, MediaFile: file, Title: title})
	h.deliver(transcodeapi.JobStarted{Job: job, Kind: transcodeapi.JobKindTranscode, MediaFile: file, Agent: agent})
	live.observe(bus.EventOf(transcodeapi.JobProgressed{Job: job, MediaFile: file, Stage: transcodeapi.StateUploading, Progress: encoded}))

	rows, err := h.service.Pipeline(t.Context(), admin, title)
	if err != nil {
		t.Fatal(err)
	}
	step := rows[0].Steps.Transcode
	if step.State != api.StepRunning || step.Phase != string(transcodeapi.StateUploading) || step.Agent == nil || *step.Agent != agent {
		t.Errorf("transcode step = %+v, want RUNNING UPLOADING on the agent", step)
	}
	if step.Percent == nil || *step.Percent != encodedPercent {
		t.Errorf("transcode percent = %v, want 8", step.Percent)
	}

	h.deliver(libraryapi.FileTranscoded{MediaFile: file, OldSize: oldSize, NewSize: newSize})
	if got := h.row(title).Steps.Transcode; got.State != api.StepDone || got.At == nil {
		t.Errorf("transcode step = %+v, want DONE with a time", got)
	}
}

func TestLiveProgressForgetsAWhisperJobThatFinishesOrFails(t *testing.T) {
	job, file := domain.NewID[domain.JobID](), domain.NewID[domain.MediaFileID]()
	for _, end := range []domain.Message{
		transcodeapi.WhisperCompleted{Job: job, MediaFile: file},
		transcodeapi.JobFailed{Job: job, Kind: transcodeapi.JobKindWhisper, MediaFile: file, Reason: leaseExpired},
	} {
		live := newLiveProgress()
		live.observe(bus.EventOf(transcodeapi.JobProgressed{Job: job, MediaFile: file, Progress: encoded}))

		live.observe(bus.EventOf(end))

		if len(live.jobs) != 0 {
			t.Errorf("jobs after %s = %+v, want none", end.Type(), live.jobs)
		}
	}
}

func TestRequestersDoNotSeeReleaseNamesInSteps(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	movieWithFile(h, title)
	rows := get[[]PipelineRowResponse](t, h.serve(requesterOf(h, title)), "/api/activity/pipeline?title="+string(title), http.StatusOK)
	if len(rows) != 1 || rows[0].Steps.Download.Release != "" || rows[0].Steps.Download.State != string(api.StepDone) {
		t.Errorf("rows = %+v, want the done download step without its release", rows)
	}
}

func TestPipelineRequestsQueryReturnsEachRequestsStage(t *testing.T) {
	h := newHarness(t)
	first, second := [2]int{1, 1}, [2]int{2, 1}
	title, episodes := h.wantedSeries(first, second)
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(acquisitionapi.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Episodes: episodes[1:], Release: releaseName})
	user := domain.NewID[domain.UserID]()
	seasonTwo := requestsapi.Request{
		ID: domain.NewID[domain.RequestID](), User: user, Title: &title, Scope: requestsapi.ScopeSeasons,
		Seasons: []int{second[0]}, Status: requestsapi.StatusProcessing,
	}
	allSeasons := requestsapi.Request{
		ID: domain.NewID[domain.RequestID](), User: user, Title: &title, Scope: requestsapi.ScopeAllSeasons,
		Status: requestsapi.StatusProcessing,
	}
	h.requests.PutRequest(seasonTwo)
	h.requests.PutRequest(allSeasons)

	me := h.serve(&domain.Principal{User: user})
	rows := get[[]PipelineRowResponse](t, me,
		"/api/activity/pipeline?requests="+string(allSeasons.ID)+"&requests="+string(seasonTwo.ID), http.StatusOK)
	if len(rows) != 2 || *rows[0].RequestID != string(allSeasons.ID) || rows[0].Stage != string(api.StageRequested) ||
		*rows[1].RequestID != string(seasonTwo.ID) || rows[1].Stage != string(api.StageDownloading) {
		t.Errorf("rows = %+v, want all seasons REQUESTED then season 2 DOWNLOADING", rows)
	}
	get[any](t, me, "/api/activity/pipeline?requests="+string(seasonTwo.ID)+"&active=true", http.StatusBadRequest)
	stranger := h.serve(&domain.Principal{User: domain.NewID[domain.UserID]()})
	if hidden := get[[]PipelineRowResponse](t, stranger, "/api/activity/pipeline?requests="+string(seasonTwo.ID), http.StatusOK); len(hidden) != 0 {
		t.Errorf("stranger's rows = %+v, want none", hidden)
	}
}
