package transcode

import (
	"context"

	acquisitionapi "magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/bus"
	"magpie/internal/transcode/api"
)

const (
	handlerCutoffMet    = "transcode.queue-on-cutoff-met"
	handlerFileSwapped  = "transcode.swapped-on-file-transcoded"
	handlerSwapRejected = "transcode.fail-on-swap-rejected"
	handlerFileDeleted  = "transcode.cancel-on-file-deleted"
	handlerTitleRemoved = "transcode.cancel-on-title-removed"
	handlerRunAgentJob  = "transcode.queue-agent-job"
)

func handle[T any](name, eventType string, fn func(ctx context.Context, payload T) error) bus.Handler {
	return bus.Handler{
		Name:       name,
		EventTypes: []string{eventType},
		Handle: func(ctx context.Context, ev bus.Event) error {
			payload, err := bus.Decode[T](ev)
			if err != nil {
				return err
			}
			return fn(ctx, payload)
		},
	}
}

func newCutoffMetHandler(s *JobService) bus.Handler {
	return handle(handlerCutoffMet, acquisitionapi.TypeCutoffMet, s.QueueOnCutoff)
}

func newRunAgentJobHandler(s *JobService) bus.Handler {
	return handle(handlerRunAgentJob, api.TypeRunAgentJob, s.QueueWhisper)
}

func newFileTranscodedHandler(s *JobService) bus.Handler {
	return handle(handlerFileSwapped, libraryapi.TypeFileTranscoded, func(ctx context.Context, e libraryapi.FileTranscoded) error {
		return s.Swapped(ctx, e)
	})
}

func newSwapRejectedHandler(s *JobService) bus.Handler {
	return handle(handlerSwapRejected, libraryapi.TypeTranscodeSwapRejected, func(ctx context.Context, e libraryapi.TranscodeSwapRejected) error {
		return s.SwapRejected(ctx, e)
	})
}

func newFileDeletedHandler(s *JobService) bus.Handler {
	return handle(handlerFileDeleted, libraryapi.TypeFileDeleted, func(ctx context.Context, e libraryapi.FileDeleted) error {
		reason := ReasonFileDeleted
		if e.Reason == libraryapi.DeleteUpgraded {
			reason = ReasonUpgraded
		}
		return s.CancelForFile(ctx, e.MediaFile, reason)
	})
}

func newTitleRemovedHandler(s *JobService) bus.Handler {
	return handle(handlerTitleRemoved, catalogapi.TypeTitleRemoved, func(ctx context.Context, e catalogapi.TitleRemoved) error {
		return s.CancelForTitle(ctx, e.Title)
	})
}
