package catalog_test

import (
	"slices"
	"testing"

	"magpie/internal/catalog"
	"magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	requestsapi "magpie/internal/requests/api"
)

func (h *harness) deliverFileDeleted(m libraryapi.FileDeleted) {
	h.t.Helper()
	if err := h.handle(catalog.NewFileDeletedHandler(h.service), m); err != nil {
		h.t.Fatalf("handling %s: %v", m.Type(), err)
	}
}

func TestOnlyARemovedRootFolderUnmonitorsItsMovie(t *testing.T) {
	for reason, monitored := range map[libraryapi.DeleteReason]bool{libraryapi.DeleteRootFolderRemoved: false, libraryapi.DeleteRemoved: true} {
		h := newHarness(t)
		title := addMovie(t, h, conclave())

		h.deliverFileDeleted(libraryapi.FileDeleted{Title: title.ID, Episodes: []domain.EpisodeRef{}, Reason: reason})

		if h.view(title.ID).Monitored != monitored {
			t.Errorf("%s: movie monitored = %v, want %v", reason, !monitored, monitored)
		}
	}
}

func TestARemovedRootFolderUnmonitorsOnlyTheEpisodesOfItsFiles(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, requestsapi.ScopeAllSeasons), airedSeasons()...)
	episodes := h.episodes(title.ID)
	gone := episodes[slices.IndexFunc(episodes, monitored)]

	h.deliverFileDeleted(libraryapi.FileDeleted{
		Title: title.ID, Episodes: []domain.EpisodeRef{{Episode: gone.ID}}, Reason: libraryapi.DeleteRootFolderRemoved,
	})

	changed := events[api.MonitoringChanged](h)
	if len(changed) != 1 || !slices.Equal(changed[0].Removed, []domain.EpisodeID{gone.ID}) {
		t.Errorf("MonitoringChanged = %+v, want only %s removed", changed, gone.ID)
	}
	if !h.view(title.ID).Monitored {
		t.Error("series unmonitored, want only the episode")
	}
}
