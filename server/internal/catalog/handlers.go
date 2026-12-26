package catalog

import (
	"context"

	libraryapi "magpie/internal/library/api"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/settings"
	requestsapi "magpie/internal/requests/api"

	"github.com/bwees/gusset"
)

func (s *Service) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.addTitle, gusset.HandlerOptions{Attempts: attempts, Timeout: titleTimeout})
	h.Job(s.matchFound, gusset.HandlerOptions{Attempts: attempts, Timeout: titleTimeout, Workers: matchWorkers})
	h.Job(s.refreshQueued, gusset.HandlerOptions{Attempts: attempts, Timeout: titleTimeout})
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
	h.Event(func(ctx context.Context, e libraryapi.FolderFound) error {
		return s.jobs.Enqueue(ctx, MatchFolder{Found: e, Wait: matchRetryFirst})
	})
	h.Event(func(ctx context.Context, e requestsapi.LastOwnerRemoved) error {
		return s.jobs.Enqueue(ctx, RemoveTitle{Title: e.Title})
	})
}

// requestApproved monitors a tracked Title at once, or queues the TMDB fetch.
func (s *Service) requestApproved(ctx context.Context, e requestsapi.RequestApproved) error {
	handled, err := s.MonitorTracked(ctx, e)
	if err != nil || handled {
		return err
	}
	return s.jobs.Enqueue(ctx, AddTitle{Request: e})
}

// fileDeleted unmonitors what a removed root folder held, so Magpie does not download it again.
func (s *Service) fileDeleted(ctx context.Context, e libraryapi.FileDeleted) error {
	if e.Reason != libraryapi.DeleteRootFolderRemoved {
		return nil
	}
	return s.UnmonitorFile(ctx, e)
}

// serviceHealthChanged resumes metadata refresh once the platform sees a working TMDB key.
func (s *Service) serviceHealthChanged(ctx context.Context, e platformapi.ServiceHealthChanged) error {
	if e.Service != platformapi.ServiceTMDB || !e.Healthy {
		return nil
	}
	return s.ResumeRefresh(ctx)
}
