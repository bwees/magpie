package activity

import (
	"context"
	"math"
	"sync"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
)

type downloadSample struct {
	state    acquisitionapi.DownloadState
	progress float64
	speedBps int64
	eta      time.Duration
}

type jobSample struct {
	phase    transcodeapi.JobState
	progress float64
	eta      time.Duration
}

// LiveProgress keeps the newest progress of each running download and transcode job, so pipeline reads
// can show the percent, phase, speed and time left. After a restart, the values are unknown until the next sample.
type LiveProgress struct {
	mu        sync.RWMutex
	downloads map[domain.DownloadID]downloadSample
	jobs      map[domain.JobID]jobSample
}

func NewLiveProgress() *LiveProgress {
	return &LiveProgress{downloads: map[domain.DownloadID]downloadSample{}, jobs: map[domain.JobID]jobSample{}}
}

func (l *LiveProgress) RegisterHandlers(h *gusset.Handlers) {
	h.Event(func(_ context.Context, e acquisitionapi.DownloadProgressed) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.downloads[e.Download] = downloadSample{state: e.State, progress: e.Progress, speedBps: e.SpeedBps, eta: e.ETA.Std()}
		return nil
	})
	h.Event(func(ctx context.Context, e acquisitionapi.DownloadCompleted) error {
		return forget(ctx, l, l.downloads, e.Download)
	})
	h.Event(func(ctx context.Context, e acquisitionapi.DownloadFailed) error {
		return forget(ctx, l, l.downloads, e.Download)
	})
	h.Event(func(ctx context.Context, e acquisitionapi.DownloadRemoved) error {
		return forget(ctx, l, l.downloads, e.Download)
	})

	h.Event(func(_ context.Context, e transcodeapi.JobProgressed) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.jobs[e.Job] = jobSample{phase: e.Stage, progress: e.Progress, eta: e.ETA.Std()}
		return nil
	})
	h.Event(func(ctx context.Context, e transcodeapi.TranscodeVerified) error {
		return forget(ctx, l, l.jobs, e.Job)
	})
	h.Event(func(ctx context.Context, e transcodeapi.WhisperCompleted) error { return forget(ctx, l, l.jobs, e.Job) })
	h.Event(func(ctx context.Context, e transcodeapi.JobFailed) error { return forget(ctx, l, l.jobs, e.Job) })
	h.Event(func(ctx context.Context, e transcodeapi.JobCancelled) error { return forget(ctx, l, l.jobs, e.Job) })
}

// forget removes the sample of a download or a job once the transaction that ends it commits.
func forget[K comparable, V any](ctx context.Context, l *LiveProgress, samples map[K]V, id K) error {
	gusset.AfterCommit(ctx, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(samples, id)
	})
	return nil
}

// overlay adds the live values to a row's running download and transcode steps.
func (l *LiveProgress) overlay(row *api.PipelineRow) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if row.Download != nil && row.Steps.Download.State == api.StepRunning {
		if s, ok := l.downloads[*row.Download]; ok {
			step := &row.Steps.Download
			step.Phase, step.Percent = string(s.state), percentOf(s.progress)
			step.SpeedBps, step.Remaining = &s.speedBps, &s.eta
		}
	}
	if job := row.Steps.Transcode.Job; job != nil && row.Steps.Transcode.State == api.StepRunning {
		if s, ok := l.jobs[*job]; ok {
			step := &row.Steps.Transcode
			step.Phase, step.Percent, step.Remaining = string(s.phase), percentOf(s.progress), &s.eta
		}
	}
}

func percentOf(fraction float64) *int {
	value := int(math.Round(fraction * percent))
	return &value
}
