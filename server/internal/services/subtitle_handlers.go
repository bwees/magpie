package services

import (
	"context"

	"magpie/internal/events"

	"github.com/bwees/gusset"
)

func (s *SubtitleService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.searchFile, gusset.HandlerOptions{Attempts: subtitleJobAttempts, Timeout: searchTimeout, Workers: searchWorkers})
	// One worker is sufficient, because drainLock lets only one pass run.
	h.Job(func(ctx context.Context, _ DrainDownloads) error { return s.drainDownloads(ctx) },
		gusset.HandlerOptions{Attempts: subtitleJobAttempts, Timeout: passTimeout, Workers: 1})
	// A recompute waits for a search that holds the lock of a file.
	h.Job(s.recompute, gusset.HandlerOptions{Attempts: subtitleJobAttempts, Timeout: searchTimeout})
	h.Job(s.removeSidecars, gusset.HandlerOptions{Attempts: subtitleJobAttempts})
	h.Job(s.storeWhisper, gusset.HandlerOptions{Attempts: subtitleJobAttempts})
	h.ScheduleFunc(s.sweepTimes, s.Sweep, gusset.HandlerOptions{Attempts: subtitleJobAttempts, Timeout: passTimeout})

	h.Event(s.recordImport)
	h.Event(s.recordTranscode)
	h.Event(s.followRename)
	h.Event(s.forgetFile)
	h.Event(s.rerun)
	h.Event(func(ctx context.Context, e events.LanguagesChanged) error {
		return s.jobs.Enqueue(ctx, RecomputeWanted{Title: e.Title})
	})
	h.Event(func(ctx context.Context, e events.WhisperCompleted) error {
		return s.jobs.Enqueue(ctx, StoreWhisper(e))
	})
	h.Event(s.whisperFailed)
}
