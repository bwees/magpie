package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

// Names of the schedules that also run without their time: at the start, or when a person asks.
const (
	indexerSync = "acquisition.IndexerSync"
	trashSync   = "acquisition.TrashSync"
)

const (
	trashSyncInterval = 24 * time.Hour

	// Attempts, chosen for how long the outside system may be away: seconds, some minutes, a quarter of an hour
	// and more.
	quickAttempts          = 3
	feedAttempts           = 4
	acquisitionJobAttempts = 5
	syncAttempts           = 6
	longSyncAttempts       = 7
	// onlyAttempt is for work that the next run repeats soon anyway.
	onlyAttempt = 1

	// clientCheckTimeout keeps an unreachable qBittorrent from holding up the start.
	clientCheckTimeout = 5 * time.Second
	feedTimeout        = 5 * time.Minute
	// downloadTimeout is enough for a grab that tries many releases, or for the deletion of a large folder.
	downloadTimeout = 10 * time.Minute
	syncTimeout     = 30 * time.Minute
	rescoreTimeout  = time.Hour
)

func (s *IndexerService) RegisterHandlers(h *gusset.Handlers) {
	times := everySetting(s.settings, IndexerOptionsKey, func(o IndexerOptions) settings.Duration { return o.SyncInterval })
	h.ScheduleFunc(times, s.SyncIndexers, gusset.HandlerOptions{Name: indexerSync, Attempts: syncAttempts, Timeout: syncTimeout})
}

// OnStart fills the indexer list right away instead of an hour after the first boot.
func (s *IndexerService) OnStart(ctx context.Context) error {
	return s.jobs.RunSchedule(ctx, indexerSync)
}

func (s *TrashSyncService) RegisterHandlers(h *gusset.Handlers) {
	times := everySetting(s.settings, repositories.TrashSyncEnabledKey, func(on bool) settings.Duration {
		if !on {
			return 0
		}
		return settings.Duration(trashSyncInterval)
	})
	h.ScheduleFunc(times, s.Sync, gusset.HandlerOptions{Name: trashSync, Attempts: longSyncAttempts, Timeout: syncTimeout})
}

func (s *CutoffService) RegisterHandlers(h *gusset.Handlers) {
	// One at a time, because a rescore of the whole library keeps a processor busy.
	h.Job(s.Rescore, gusset.HandlerOptions{Attempts: acquisitionJobAttempts, Timeout: rescoreTimeout, Workers: 1})

	h.Event(s.RecordImport)
	h.Event(s.RecordTranscode)
	h.Event(s.Forget)
	h.Event(func(ctx context.Context, e events.ProfileChanged) error { return s.RescoreTitle(ctx, e.Title) })
}

func (s *SearchService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.runQueued, gusset.HandlerOptions{Attempts: acquisitionJobAttempts})
	h.Job(s.SyncFeed, gusset.HandlerOptions{Attempts: feedAttempts, Timeout: feedTimeout})

	times := func(interval func(Schedules) settings.Duration) func(context.Context) (string, error) {
		return everySetting(s.settings, SchedulesKey, interval)
	}
	sweep := gusset.HandlerOptions{Attempts: longSyncAttempts, Timeout: syncTimeout}
	h.ScheduleFunc(times(func(s Schedules) settings.Duration { return s.RSSInterval }), s.QueueFeeds)
	h.ScheduleFunc(times(func(s Schedules) settings.Duration { return s.MissingSweepInterval }), s.SweepMissing, sweep)
	h.ScheduleFunc(times(func(s Schedules) settings.Duration { return s.CutoffSweepInterval }), s.SweepCutoffUnmet, sweep)
	h.Schedule(every(domain.PendingCheckInterval), s.ReviewPending, gusset.HandlerOptions{Attempts: onlyAttempt, Timeout: feedTimeout})

	h.Event(s.SearchAdded)
	h.Event(s.SearchMonitored)
	h.Event(s.SearchReleased)
	h.Event(s.ForgetTitle)
	h.Event(s.Regrab)
}

func (s *DownloadService) RegisterHandlers(h *gusset.Handlers) {
	quick := gusset.HandlerOptions{Attempts: quickAttempts, Timeout: downloadTimeout}
	h.Job(s.Settle, quick)
	h.Job(s.Check, quick)
	patient := gusset.HandlerOptions{Attempts: acquisitionJobAttempts, Timeout: downloadTimeout}
	h.Job(s.RemoveTitle, patient)
	h.Job(s.ReleaseImported, patient)
	h.Job(s.DropFailedImport, patient)

	h.ScheduleFunc(s.PollTimes, s.Poll, gusset.HandlerOptions{Attempts: onlyAttempt})
	h.Schedule(every(SeedingGoalCheckInterval), s.CheckSeedingGoals, gusset.HandlerOptions{Timeout: downloadTimeout})

	h.Event(s.fileImported)
	h.Event(s.importFailed)
	h.Event(func(ctx context.Context, e events.ImportRemoved) error {
		return s.jobs.Enqueue(ctx, DropFailedImport{Download: e.Download})
	})
}

// OnStart logs an unsupported or unreachable qBittorrent. Grabs check it again and are refused while it is
// below 5.2.
func (s *DownloadService) OnStart(ctx context.Context) error {
	check, cancel := context.WithTimeout(ctx, clientCheckTimeout)
	defer cancel()
	if err := s.CheckClient(check); err != nil {
		slog.WarnContext(ctx, "qBittorrent check failed; grabs are refused until it passes", "error", err)
	}
	return nil
}

func (s *DownloadService) fileImported(ctx context.Context, e events.FileImported) error {
	if e.Download == nil {
		return nil
	}
	return s.MarkImported(ctx, *e.Download)
}

// importFailed keeps a download whose import waits for the user, and queues dropping one Library gave up on.
func (s *DownloadService) importFailed(ctx context.Context, e events.ImportFailed) error {
	switch {
	case e.Retryable:
		return nil
	case e.Manual:
		return s.AwaitUser(ctx, e.Download)
	}
	return s.jobs.Enqueue(ctx, DropFailedImport{Download: e.Download})
}

// emit publishes an event that belongs to no transaction, such as a progress. A failure is only logged.
func emit(ctx context.Context, events *gusset.Events, e domain.Message) {
	if err := events.Publish(ctx, e); err != nil {
		slog.ErrorContext(ctx, "publishing an event", "type", fmt.Sprintf("%T", e), "error", err)
	}
}
