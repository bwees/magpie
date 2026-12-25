package services

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

func (s *CatalogService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.addTitle, gusset.HandlerOptions{Attempts: attempts, Timeout: TitleTimeout})
	h.Job(s.matchFound, gusset.HandlerOptions{Attempts: attempts, Timeout: TitleTimeout, Workers: matchWorkers})
	h.Job(s.refreshQueued, gusset.HandlerOptions{Attempts: attempts, Timeout: TitleTimeout})
	h.Job(s.removeQueued, gusset.HandlerOptions{Attempts: attempts})

	refresh := gusset.HandlerOptions{Attempts: attempts, Timeout: refreshTimeout}
	h.ScheduleFunc(settings.Every(s.settings, movieRefreshInterval), s.RefreshMovies, refresh)
	h.ScheduleFunc(settings.Every(s.settings, continuingSeriesRefreshInterval), s.RefreshContinuingSeries, refresh)
	h.ScheduleFunc(settings.Every(s.settings, endedSeriesRefreshInterval), s.RefreshEndedSeries, refresh)
	h.ScheduleFunc(settings.Every(s.settings, releaseClockInterval), s.RunReleaseClock, gusset.HandlerOptions{Attempts: attempts})

	h.Event(s.requestApproved)
	h.Event(s.fileDeleted)
	h.Event(s.serviceHealthChanged)
	h.Event(s.ReplaceProfile)
	h.Event(func(ctx context.Context, e events.FolderFound) error {
		return s.jobs.Enqueue(ctx, MatchFolder{Found: e, Wait: matchRetryFirst})
	})
	h.Event(func(ctx context.Context, e events.LastOwnerRemoved) error {
		return s.jobs.Enqueue(ctx, RemoveTitle{Title: e.Title})
	})
}

// requestApproved monitors a tracked Title at once, or queues the TMDB fetch.
func (s *CatalogService) requestApproved(ctx context.Context, e events.RequestApproved) error {
	handled, err := s.MonitorTracked(ctx, e)
	if err != nil || handled {
		return err
	}
	return s.jobs.Enqueue(ctx, AddTitle{Request: e})
}

// fileDeleted unmonitors what a removed root folder held, so Magpie does not download it again.
func (s *CatalogService) fileDeleted(ctx context.Context, e events.FileDeleted) error {
	if e.Reason != events.DeleteRootFolderRemoved {
		return nil
	}
	return s.UnmonitorFile(ctx, e)
}

// serviceHealthChanged resumes metadata refresh once the platform sees a working TMDB key.
func (s *CatalogService) serviceHealthChanged(ctx context.Context, e events.ServiceHealthChanged) error {
	if e.Service != domain.ServiceTMDB || !e.Healthy {
		return nil
	}
	return s.ResumeRefresh(ctx)
}
