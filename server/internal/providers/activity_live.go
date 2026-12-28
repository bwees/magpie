package providers

import (
	"context"
	"math"
	"sync"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset"
)

type jobSample struct {
	phase    domain.JobState
	progress float64
	eta      time.Duration
}

// LiveProgress keeps the newest progress of each running download and transcode job, so pipeline reads
// can show the percent, phase, speed and time left. After a restart, the values are unknown until the next sample.
type LiveProgress struct {
	mu        sync.RWMutex
	downloads map[domain.DownloadID]events.DownloadProgressed
	Jobs      map[domain.JobID]jobSample
}

func NewLiveProgress() *LiveProgress {
	return &LiveProgress{downloads: map[domain.DownloadID]events.DownloadProgressed{}, Jobs: map[domain.JobID]jobSample{}}
}

func (l *LiveProgress) RegisterHandlers(h *gusset.Handlers) {
	h.Event(func(_ context.Context, e events.DownloadProgressed) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.downloads[e.Download] = e
		return nil
	})
	h.Event(func(ctx context.Context, e events.DownloadCompleted) error {
		return forget(ctx, l, l.downloads, e.Download)
	})
	h.Event(func(ctx context.Context, e events.DownloadFailed) error {
		return forget(ctx, l, l.downloads, e.Download)
	})
	h.Event(func(ctx context.Context, e events.DownloadRemoved) error {
		return forget(ctx, l, l.downloads, e.Download)
	})

	h.Event(func(_ context.Context, e events.JobProgressed) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.Jobs[e.Job] = jobSample{phase: e.Stage, progress: e.Progress, eta: e.ETA.Std()}
		return nil
	})
	h.Event(func(ctx context.Context, e events.TranscodeVerified) error {
		return forget(ctx, l, l.Jobs, e.Job)
	})
	h.Event(func(ctx context.Context, e events.WhisperCompleted) error { return forget(ctx, l, l.Jobs, e.Job) })
	h.Event(func(ctx context.Context, e events.JobFailed) error { return forget(ctx, l, l.Jobs, e.Job) })
	h.Event(func(ctx context.Context, e events.JobCancelled) error { return forget(ctx, l, l.Jobs, e.Job) })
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

// Download returns the newest progress of a running download. ok is false until a poll has seen it.
func (l *LiveProgress) Download(id domain.DownloadID) (progress events.DownloadProgressed, ok bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	progress, ok = l.downloads[id]
	return progress, ok
}

// Overlay adds the live values to a row's running download and transcode steps.
func (l *LiveProgress) Overlay(row *domain.PipelineRow) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if row.Download != nil && row.Steps.Download.State == domain.StepRunning {
		if s, ok := l.downloads[*row.Download]; ok {
			step := &row.Steps.Download
			step.Phase, step.Percent = string(s.State), percentOf(s.Progress)
			step.SpeedBps, step.Remaining = &s.SpeedBps, new(s.ETA.Std())
		}
	}
	if job := row.Steps.Transcode.Job; job != nil && row.Steps.Transcode.State == domain.StepRunning {
		if s, ok := l.Jobs[*job]; ok {
			step := &row.Steps.Transcode
			step.Phase, step.Percent, step.Remaining = string(s.phase), percentOf(s.progress), &s.eta
		}
	}
}

func percentOf(fraction float64) *int {
	value := int(math.Round(fraction * domain.ActivityPercent))
	return &value
}
