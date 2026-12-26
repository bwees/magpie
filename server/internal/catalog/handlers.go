package catalog

import (
	"context"

	acquisitionapi "magpie/internal/acquisition/api"
	libraryapi "magpie/internal/library/api"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/bus"
	"magpie/internal/platform/jobs"
	requestsapi "magpie/internal/requests/api"
)

const (
	handlerRequestApproved  = "catalog.add-title-on-request-approved"
	handlerTmdbHealth       = "catalog.resume-refresh-on-tmdb-healthy"
	handlerFolderFound      = "catalog.match-on-folder-found"
	handlerProfileDeleted   = "catalog.reassign-titles-on-profile-deleted"
	handlerFileDeleted      = "catalog.unmonitor-on-root-folder-removed"
	handlerLastOwnerRemoved = "catalog.remove-on-last-owner-removed"
)

// newFileDeletedHandler unmonitors what a removed root folder held, so Magpie does not download it again.
func newFileDeletedHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerFileDeleted,
		EventTypes: []string{libraryapi.TypeFileDeleted},
		Handle: func(ctx context.Context, ev bus.Event) error {
			deleted, err := bus.Decode[libraryapi.FileDeleted](ev)
			if err != nil || deleted.Reason != libraryapi.DeleteRootFolderRemoved {
				return err
			}
			return s.UnmonitorFile(ctx, deleted)
		},
	}
}

// newFolderFoundHandler queues matching a folder a library scan found; the match calls TMDB.
func newFolderFoundHandler(queue jobs.Enqueuer) bus.Handler {
	return bus.Handler{
		Name:       handlerFolderFound,
		EventTypes: []string{libraryapi.TypeFolderFound},
		Handle: func(ctx context.Context, ev bus.Event) error {
			found, err := bus.Decode[libraryapi.FolderFound](ev)
			if err != nil {
				return err
			}
			return queue.EnqueueTx(ctx, newMatchFolderTask(found))
		},
	}
}

// newRequestApprovedHandler monitors a tracked Title at once, or queues the TMDB fetch: handlers can't call
// TMDB inside their transaction.
func newRequestApprovedHandler(s *Service, queue jobs.Enqueuer) bus.Handler {
	return bus.Handler{
		Name:       handlerRequestApproved,
		EventTypes: []string{requestsapi.TypeRequestApproved},
		Handle: func(ctx context.Context, ev bus.Event) error {
			req, err := bus.Decode[requestsapi.RequestApproved](ev)
			if err != nil {
				return err
			}
			handled, err := s.MonitorTracked(ctx, req)
			if err != nil || handled {
				return err
			}
			return queue.EnqueueTx(ctx, addTitleTask{Request: req, Retries: addTitleRetries})
		},
	}
}

// newLastOwnerRemovedHandler queues the removal of a Title that no user keeps in their library. Removing
// deletes cached images, which a handler can't do inside its transaction.
func newLastOwnerRemovedHandler(queue jobs.Enqueuer) bus.Handler {
	return bus.Handler{
		Name:       handlerLastOwnerRemoved,
		EventTypes: []string{requestsapi.TypeLastOwnerRemoved},
		Handle: func(ctx context.Context, ev bus.Event) error {
			removed, err := bus.Decode[requestsapi.LastOwnerRemoved](ev)
			if err != nil {
				return err
			}
			return queue.EnqueueTx(ctx, removeTitleTask{Title: removed.Title})
		},
	}
}

// newProfileDeletedHandler moves a deleted profile's titles to the profile Acquisition named in its place.
func newProfileDeletedHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerProfileDeleted,
		EventTypes: []string{acquisitionapi.TypeProfileDeleted},
		Handle: func(ctx context.Context, ev bus.Event) error {
			deleted, err := bus.Decode[acquisitionapi.ProfileDeleted](ev)
			if err != nil {
				return err
			}
			return s.ReplaceProfile(ctx, deleted)
		},
	}
}

// newTmdbHealthHandler resumes metadata refresh once the platform sees a working TMDB key.
func newTmdbHealthHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerTmdbHealth,
		EventTypes: []string{platformapi.TypeServiceHealthChanged},
		Handle: func(ctx context.Context, ev bus.Event) error {
			health, err := bus.Decode[platformapi.ServiceHealthChanged](ev)
			if err != nil || health.Service != platformapi.ServiceTMDB || !health.Healthy {
				return err
			}
			return s.ResumeRefresh(ctx)
		},
	}
}
