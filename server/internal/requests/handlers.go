package requests

import (
	"context"
	"errors"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"

	"github.com/bwees/gusset"
)

func (s *Service) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.TagTitle, gusset.HandlerOptions{Attempts: tagTitleAttempts})
	h.Every(tagLibraryInterval, s.TagLibrary, gusset.HandlerOptions{Timeout: tagLibraryTimeout})

	h.Event(s.titleAdded)
	h.Event(s.titleAddFailed)
	h.Event(s.titleRemoved)
	h.Event(s.monitoringChanged)
	h.Event(func(ctx context.Context, e catalogapi.WantedReleased) error { return s.ExtendItems(ctx, e.Title) })
	h.Event(func(ctx context.Context, e catalogapi.EpisodesAnnounced) error { return s.ExtendItems(ctx, e.Title) })
	h.Event(func(ctx context.Context, e libraryapi.ItemAvailable) error {
		return s.MarkAvailable(ctx, e.Title, e.Episodes)
	})
	h.Event(s.fileImported)
	h.Event(func(ctx context.Context, e libraryapi.FileRenamed) error {
		return s.jobs.Enqueue(ctx, TagTitle{Title: e.Title})
	})
	h.Event(s.fileTranscoded)
	h.Event(func(ctx context.Context, e subtitlesapi.SubtitleAdded) error {
		return s.ResolveAction(ctx, api.IssueActionRerunSubtitles, e.Title, e.Episodes)
	})
}

func (s *Service) titleAdded(ctx context.Context, e catalogapi.TitleAdded) error {
	if e.RequestID == nil {
		return s.AdoptTitle(ctx, e.Title)
	}
	return s.LinkTitle(ctx, *e.RequestID, e.Title)
}

func (s *Service) titleAddFailed(ctx context.Context, e catalogapi.TitleAddFailed) error {
	if e.RequestID == nil {
		return nil
	}
	return s.Fail(ctx, *e.RequestID, e.Reason)
}

func (s *Service) titleRemoved(ctx context.Context, e catalogapi.TitleRemoved) error {
	if err := s.repo.forgetOwners(ctx, e.Title); err != nil {
		return err
	}
	return s.CloseForRemovedTitle(ctx, e.Title)
}

func (s *Service) monitoringChanged(ctx context.Context, e catalogapi.MonitoringChanged) error {
	if e.RequestID != nil {
		return s.LinkTitle(ctx, *e.RequestID, e.Title)
	}
	return s.ExtendItems(ctx, e.Title)
}

// fileImported resolves the REGRAB issues that a new download answers. The owner tags also go into the item's
// NFO file, so each new, renamed or transcoded file needs them again.
func (s *Service) fileImported(ctx context.Context, e libraryapi.FileImported) error {
	if e.Origin == domain.OriginDownload {
		episodes := make([]domain.EpisodeID, 0, len(e.Episodes))
		for _, ep := range e.Episodes {
			episodes = append(episodes, ep.Episode)
		}
		if err := s.ResolveAction(ctx, api.IssueActionRegrab, e.Title, episodes); err != nil {
			return err
		}
	}
	return s.jobs.Enqueue(ctx, TagTitle{Title: e.Title})
}

func (s *Service) fileTranscoded(ctx context.Context, e libraryapi.FileTranscoded) error {
	file, err := s.library.File(ctx, e.MediaFile)
	if errors.Is(err, libraryapi.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.jobs.Enqueue(ctx, TagTitle{Title: file.Title})
}
