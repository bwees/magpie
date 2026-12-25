package library

import (
	"context"

	catalogapi "magpie/internal/catalog/api"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
)

// RegisterHandlers queues a job for each event, because the disk work is too slow for the transaction of the
// publisher.
func (s *Service) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.runImport, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: importTimeout, Workers: 1})
	h.Job(s.swap, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: swapTimeout, Workers: 1})
	h.Job(s.scan, gusset.HandlerOptions{Attempts: scanAttempts, Timeout: scanStaleAfter, Workers: 1})
	h.Job(s.linkFolder, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: linkTimeout, Workers: linkWorkers})
	h.Job(s.renameEpisodes, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: metadataTimeout})
	h.Job(s.removeTitle, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: metadataTimeout})
	h.Job(s.restampETags, gusset.HandlerOptions{Attempts: diskAttempts, Timeout: metadataTimeout})
	h.Schedule(watchSyncTimes, s.SyncWatchHistory, gusset.HandlerOptions{
		Name: watchSyncName, Attempts: diskAttempts, Timeout: watchSyncStaleAfter, Workers: 1,
	})

	h.Event(s.QueueImport)
	h.Event(s.QueueLink)
	h.Event(func(ctx context.Context, e transcodeapi.TranscodeVerified) error {
		return s.jobs.Enqueue(ctx, SwapTranscode{Verified: e})
	})
	h.Event(func(ctx context.Context, e catalogapi.EpisodeGroupChanged) error {
		if len(e.Moves) == 0 {
			return nil
		}
		return s.jobs.Enqueue(ctx, RenameEpisodes{Change: e})
	})
	h.Event(func(ctx context.Context, e catalogapi.TitleRemoved) error {
		return s.jobs.Enqueue(ctx, RemoveTitleFiles{Title: e.Title, DeleteFiles: e.DeleteFiles})
	})
}

// OnStart stamps the files that a migration left without an ETag.
func (s *Service) OnStart(ctx context.Context) error {
	return s.jobs.Enqueue(ctx, RestampETags{}, gusset.EnqueueOptions{Unique: true})
}
