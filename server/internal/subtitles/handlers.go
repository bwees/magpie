package subtitles

import (
	"context"

	catalogapi "magpie/internal/catalog/api"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
)

func (s *Service) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.searchFile, gusset.HandlerOptions{Attempts: jobAttempts, Timeout: searchTimeout, Workers: searchWorkers})
	// One worker is sufficient, because drainLock lets only one pass run.
	h.Job(func(ctx context.Context, _ DrainDownloads) error { return s.drainDownloads(ctx) },
		gusset.HandlerOptions{Attempts: jobAttempts, Timeout: passTimeout, Workers: 1})
	// A recompute waits for a search that holds the lock of a file.
	h.Job(s.recompute, gusset.HandlerOptions{Attempts: jobAttempts, Timeout: searchTimeout})
	h.Job(s.removeSidecars, gusset.HandlerOptions{Attempts: jobAttempts})
	h.Job(s.storeWhisper, gusset.HandlerOptions{Attempts: jobAttempts})
	h.ScheduleFunc(s.sweepTimes, s.Sweep, gusset.HandlerOptions{Attempts: jobAttempts, Timeout: passTimeout})

	h.Event(s.recordImport)
	h.Event(s.recordTranscode)
	h.Event(s.followRename)
	h.Event(s.forgetFile)
	h.Event(s.rerun)
	h.Event(func(ctx context.Context, e catalogapi.LanguagesChanged) error {
		return s.jobs.Enqueue(ctx, RecomputeWanted{Title: e.Title})
	})
	h.Event(func(ctx context.Context, e transcodeapi.WhisperCompleted) error {
		return s.jobs.Enqueue(ctx, StoreWhisper(e))
	})
	h.Event(s.whisperFailed)
}
