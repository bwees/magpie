package requests

import (
	"context"
	"errors"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/bus"
	"magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"

	"gorm.io/gorm"
)

const (
	handlerTitleAdded     = "requests.link-on-title-added"
	handlerMonitoring     = "requests.link-on-monitoring-changed"
	handlerEpisodes       = "requests.extend-on-new-episodes"
	handlerTitleAddFailed = "requests.fail-on-title-add-failed"
	handlerItemAvailable  = "requests.mark-available-on-item-available"
	handlerRegrabDone     = "requests.resolve-regrab-on-file-imported"
	handlerSubtitlesDone  = "requests.resolve-rerun-on-subtitle-added"
	handlerTitleRemoved   = "requests.close-issues-on-title-removed"
	handlerRetag          = "requests.tag-on-file-changed"
)

// newTitleAddedHandler links the request a Title was added for. A Title added without a request goes to
// the admins.
func newTitleAddedHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerTitleAdded,
		EventTypes: []string{catalogapi.TypeTitleAdded},
		Handle: func(ctx context.Context, tx *gorm.DB, ev bus.Event) error {
			added, err := bus.Decode[catalogapi.TitleAdded](ev)
			if err != nil {
				return err
			}
			if added.RequestID == nil {
				return s.AdoptTitle(ctx, tx, added.Title)
			}
			return s.LinkTitle(ctx, tx, *added.RequestID, added.Title)
		},
	}
}

// newRetagHandler tags the Title's Jellyfin items again after a file change. A movie whose file changed
// name is a new Jellyfin item without tags.
func newRetagHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerRetag,
		EventTypes: []string{libraryapi.TypeFileImported, libraryapi.TypeFileRenamed, libraryapi.TypeFileTranscoded},
		Handle: func(ctx context.Context, tx *gorm.DB, ev bus.Event) error {
			title, err := s.changedTitle(ctx, ev)
			if err != nil || title == "" {
				return err
			}
			return s.jobs.EnqueueTx(tx, tagTitleTask{Title: title})
		},
	}
}

// changedTitle is the Title of a changed file, or "" when Library no longer has the file.
func (s *Service) changedTitle(ctx context.Context, ev bus.Event) (domain.TitleID, error) {
	switch ev.Type {
	case libraryapi.TypeFileImported:
		imported, err := bus.Decode[libraryapi.FileImported](ev)
		return imported.Title, err
	case libraryapi.TypeFileRenamed:
		renamed, err := bus.Decode[libraryapi.FileRenamed](ev)
		return renamed.Title, err
	}
	transcoded, err := bus.Decode[libraryapi.FileTranscoded](ev)
	if err != nil {
		return "", err
	}
	file, err := s.library.File(ctx, transcoded.MediaFile)
	if errors.Is(err, libraryapi.ErrNotFound) {
		return "", nil
	}
	return file.Title, err
}

// newMonitoringHandler links a request to a Title that already existed, and otherwise picks up episodes
// an admin started monitoring.
func newMonitoringHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerMonitoring,
		EventTypes: []string{catalogapi.TypeMonitoringChanged},
		Handle: func(ctx context.Context, tx *gorm.DB, ev bus.Event) error {
			changed, err := bus.Decode[catalogapi.MonitoringChanged](ev)
			if err != nil {
				return err
			}
			if changed.RequestID != nil {
				return s.LinkTitle(ctx, tx, *changed.RequestID, changed.Title)
			}
			return s.ExtendItems(ctx, tx, changed.Title)
		},
	}
}

// newEpisodesHandler adds episodes that became wanted to the requests on their Title.
func newEpisodesHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerEpisodes,
		EventTypes: []string{catalogapi.TypeWantedReleased, catalogapi.TypeEpisodesAnnounced},
		Handle: func(ctx context.Context, tx *gorm.DB, ev bus.Event) error {
			title, err := episodesTitle(ev)
			if err != nil {
				return err
			}
			return s.ExtendItems(ctx, tx, title)
		},
	}
}

func episodesTitle(ev bus.Event) (domain.TitleID, error) {
	if ev.Type == catalogapi.TypeWantedReleased {
		released, err := bus.Decode[catalogapi.WantedReleased](ev)
		return released.Title, err
	}
	announced, err := bus.Decode[catalogapi.EpisodesAnnounced](ev)
	return announced.Title, err
}

// newItemAvailableHandler counts an available movie or episodes towards the requests on the Title.
func newItemAvailableHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerItemAvailable,
		EventTypes: []string{libraryapi.TypeItemAvailable},
		Handle: func(_ context.Context, tx *gorm.DB, ev bus.Event) error {
			available, err := bus.Decode[libraryapi.ItemAvailable](ev)
			if err != nil {
				return err
			}
			return s.MarkAvailable(tx, available.Title, available.Episodes)
		},
	}
}

// newRegrabDoneHandler resolves REGRAB issues once a download replaced the reported file.
func newRegrabDoneHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerRegrabDone,
		EventTypes: []string{libraryapi.TypeFileImported},
		Handle: func(_ context.Context, tx *gorm.DB, ev bus.Event) error {
			imported, err := bus.Decode[libraryapi.FileImported](ev)
			if err != nil || imported.Origin != domain.OriginDownload {
				return err
			}
			episodes := make([]domain.EpisodeID, 0, len(imported.Episodes))
			for _, ep := range imported.Episodes {
				episodes = append(episodes, ep.Episode)
			}
			return s.ResolveAction(tx, api.IssueActionRegrab, imported.Title, episodes)
		},
	}
}

// newSubtitlesDoneHandler resolves RERUN_SUBTITLES issues once a subtitle was added for the file.
func newSubtitlesDoneHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerSubtitlesDone,
		EventTypes: []string{subtitlesapi.TypeSubtitleAdded},
		Handle: func(_ context.Context, tx *gorm.DB, ev bus.Event) error {
			added, err := bus.Decode[subtitlesapi.SubtitleAdded](ev)
			if err != nil {
				return err
			}
			return s.ResolveAction(tx, api.IssueActionRerunSubtitles, added.Title, added.Episodes)
		},
	}
}

// newTitleRemovedHandler closes the open issues of a removed Title.
func newTitleRemovedHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerTitleRemoved,
		EventTypes: []string{catalogapi.TypeTitleRemoved},
		Handle: func(_ context.Context, tx *gorm.DB, ev bus.Event) error {
			removed, err := bus.Decode[catalogapi.TitleRemoved](ev)
			if err != nil {
				return err
			}
			if err := s.repo.forgetOwners(tx, removed.Title); err != nil {
				return err
			}
			return s.CloseForRemovedTitle(tx, removed.Title)
		},
	}
}

func newTitleAddFailedHandler(s *Service) bus.Handler {
	return bus.Handler{
		Name:       handlerTitleAddFailed,
		EventTypes: []string{catalogapi.TypeTitleAddFailed},
		Handle: func(_ context.Context, tx *gorm.DB, ev bus.Event) error {
			failed, err := bus.Decode[catalogapi.TitleAddFailed](ev)
			if err != nil || failed.RequestID == nil {
				return err
			}
			return s.Fail(tx, *failed.RequestID, failed.Reason)
		},
	}
}
