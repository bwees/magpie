package transcode

import (
	"context"

	catalogapi "magpie/internal/catalog/api"
	libraryapi "magpie/internal/library/api"

	"github.com/bwees/gusset"
)

func (s *JobService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.VerifyUpload, gusset.HandlerOptions{Attempts: verifyAttempts, Timeout: verifyTimeout})
	h.Job(s.SweepBacklog, gusset.HandlerOptions{Attempts: sweepAttempts, Timeout: sweepTimeout})

	h.Event(s.QueueOnCutoff)
	h.Event(s.QueueWhisper)
	h.Event(s.Swapped)
	h.Event(s.SwapRejected)
	h.Event(s.fileDeleted)
	h.Event(func(ctx context.Context, e catalogapi.TitleRemoved) error { return s.CancelForTitle(ctx, e.Title) })
}

func (s *JobService) fileDeleted(ctx context.Context, e libraryapi.FileDeleted) error {
	reason := ReasonFileDeleted
	if e.Reason == libraryapi.DeleteUpgraded {
		reason = ReasonUpgraded
	}
	return s.CancelForFile(ctx, e.MediaFile, reason)
}
