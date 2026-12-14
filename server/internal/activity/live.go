package activity

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	"magpie/internal/platform/bus"
	transcodeapi "magpie/internal/transcode/api"

	"go.uber.org/fx"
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
// can show the percent, phase, speed and time left. The events are ephemeral: after a restart the
// values are unknown until the next sample.
type LiveProgress struct {
	mu        sync.RWMutex
	downloads map[domain.DownloadID]downloadSample
	jobs      map[domain.JobID]jobSample
}

func newLiveProgress() *LiveProgress {
	return &LiveProgress{downloads: map[domain.DownloadID]downloadSample{}, jobs: map[domain.JobID]jobSample{}}
}

// NewLiveProgress follows the bus while the app runs.
func NewLiveProgress(lc fx.Lifecycle, b *bus.Bus) *LiveProgress {
	live := newLiveProgress()
	var unsubscribe func()
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			unsubscribe = b.Subscribe(live.observe)
			return nil
		},
		OnStop: func(context.Context) error {
			unsubscribe()
			return nil
		},
	})
	return live
}

// observe keeps progress samples and forgets them when the download or job ends.
func (l *LiveProgress) observe(ev bus.Event) {
	switch ev.Type {
	case acquisitionapi.TypeDownloadProgressed:
		if p, err := bus.Decode[acquisitionapi.DownloadProgressed](ev); err == nil {
			l.setDownload(p.Download, downloadSample{state: p.State, progress: p.Progress, speedBps: p.SpeedBps, eta: p.ETA})
		}
	case acquisitionapi.TypeDownloadCompleted, acquisitionapi.TypeDownloadFailed, acquisitionapi.TypeDownloadRemoved:
		if d, err := refOf[downloadRef](ev); err == nil {
			l.forgetDownload(d.Download)
		}
	case transcodeapi.TypeJobProgressed:
		if p, err := bus.Decode[transcodeapi.JobProgressed](ev); err == nil {
			l.setJob(p.Job, jobSample{phase: p.Stage, progress: p.Progress, eta: p.ETA})
		}
	case transcodeapi.TypeTranscodeVerified, transcodeapi.TypeWhisperCompleted, transcodeapi.TypeJobFailed, transcodeapi.TypeJobCancelled:
		if j, err := refOf[jobRef](ev); err == nil {
			l.forgetJob(j.Job)
		}
	}
}

// downloadRef and jobRef read the ID that every ending event of a download or job carries.
type downloadRef struct {
	Download domain.DownloadID `json:"download"`
}

type jobRef struct {
	Job domain.JobID `json:"job"`
}

// refOf reads a ref from any event payload. In-process events carry their own struct, not a ref.
func refOf[T downloadRef | jobRef](ev bus.Event) (T, error) {
	var ref T
	raw, err := json.Marshal(ev.Payload)
	if err != nil {
		return ref, err
	}
	return ref, json.Unmarshal(raw, &ref)
}

func (l *LiveProgress) setDownload(id domain.DownloadID, s downloadSample) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.downloads[id] = s
}

func (l *LiveProgress) forgetDownload(id domain.DownloadID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.downloads, id)
}

func (l *LiveProgress) setJob(id domain.JobID, s jobSample) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.jobs[id] = s
}

func (l *LiveProgress) forgetJob(id domain.JobID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.jobs, id)
}

// overlay adds the live values to a row's running download and transcode steps. A nil LiveProgress adds
// nothing.
func (l *LiveProgress) overlay(row *api.PipelineRow) {
	if l == nil {
		return
	}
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

// percentOf turns a 0..1 fraction into a whole percent.
func percentOf(fraction float64) *int {
	value := int(math.Round(fraction * percent))
	return &value
}
