package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

func (s *RequestService) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.TagTitle, gusset.HandlerOptions{Attempts: tagTitleAttempts})
	h.Every(tagLibraryInterval, s.TagLibrary, gusset.HandlerOptions{Timeout: tagLibraryTimeout})

	h.Event(s.titleAdded)
	h.Event(s.titleAddFailed)
	h.Event(s.titleRemoved)
	h.Event(s.monitoringChanged)
	h.Event(func(ctx context.Context, e events.WantedReleased) error { return s.ExtendItems(ctx, e.Title) })
	h.Event(func(ctx context.Context, e events.EpisodesAnnounced) error { return s.ExtendItems(ctx, e.Title) })
	h.Event(func(ctx context.Context, e events.ItemAvailable) error {
		return s.MarkAvailable(ctx, e.Title, e.Episodes)
	})
	h.Event(s.fileImported)
	h.Event(func(ctx context.Context, e events.FileRenamed) error {
		return s.jobs.Enqueue(ctx, TagTitle{Title: e.Title})
	})
	h.Event(s.fileTranscoded)
	h.Event(func(ctx context.Context, e events.SubtitleAdded) error {
		return s.ResolveAction(ctx, events.IssueActionRerunSubtitles, e.Title, e.Episodes)
	})
}

func (s *RequestService) titleAdded(ctx context.Context, e events.TitleAdded) error {
	if e.RequestID == nil {
		return s.AdoptTitle(ctx, e.Title)
	}
	return s.LinkTitle(ctx, *e.RequestID, e.Title)
}

func (s *RequestService) titleAddFailed(ctx context.Context, e events.TitleAddFailed) error {
	if e.RequestID == nil {
		return nil
	}
	return s.Fail(ctx, *e.RequestID, e.Reason)
}

func (s *RequestService) titleRemoved(ctx context.Context, e events.TitleRemoved) error {
	if err := s.requests.ForgetOwners(ctx, e.Title); err != nil {
		return err
	}
	return s.CloseForRemovedTitle(ctx, e.Title)
}

func (s *RequestService) monitoringChanged(ctx context.Context, e events.MonitoringChanged) error {
	if e.RequestID != nil {
		return s.LinkTitle(ctx, *e.RequestID, e.Title)
	}
	return s.ExtendItems(ctx, e.Title)
}

// fileImported resolves the REGRAB issues that a new download answers. The owner tags also go into the item's
// NFO file, so each new, renamed or transcoded file needs them again.
func (s *RequestService) fileImported(ctx context.Context, e events.FileImported) error {
	if e.Origin == domain.OriginDownload {
		episodes := make([]domain.EpisodeID, 0, len(e.Episodes))
		for _, ep := range e.Episodes {
			episodes = append(episodes, ep.Episode)
		}
		if err := s.ResolveAction(ctx, events.IssueActionRegrab, e.Title, episodes); err != nil {
			return err
		}
	}
	return s.jobs.Enqueue(ctx, TagTitle{Title: e.Title})
}

func (s *RequestService) fileTranscoded(ctx context.Context, e events.FileTranscoded) error {
	file, err := s.library.File(ctx, e.MediaFile)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.jobs.Enqueue(ctx, TagTitle{Title: file.Title})
}
