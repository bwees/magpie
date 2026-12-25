package services

import (
	"context"

	"magpie/internal/events"

	"github.com/bwees/gusset"
)

func (s *TranscodeService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.VerifyUpload, gusset.HandlerOptions{Attempts: verifyAttempts, Timeout: verifyTimeout})
	h.Job(s.SweepBacklog, gusset.HandlerOptions{Attempts: sweepAttempts, Timeout: sweepTimeout})

	h.Event(s.QueueOnCutoff)
	h.Event(s.QueueWhisper)
	h.Event(s.Swapped)
	h.Event(s.SwapRejected)
	h.Event(s.fileDeleted)
	h.Event(func(ctx context.Context, e events.TitleRemoved) error { return s.CancelForTitle(ctx, e.Title) })
}

func (s *TranscodeService) fileDeleted(ctx context.Context, e events.FileDeleted) error {
	reason := ReasonFileDeleted
	if e.Reason == events.DeleteUpgraded {
		reason = ReasonUpgraded
	}
	return s.CancelForFile(ctx, e.MediaFile, reason)
}
