package catalog_test

import (
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
)

func TestOnlyARemovedRootFolderUnmonitorsItsMovie(t *testing.T) {
	for reason, monitored := range map[events.DeleteReason]bool{events.DeleteRootFolderRemoved: false, events.DeleteRemoved: true} {
		h := newHarness(t)
		title := addMovie(t, h, conclave())

		h.deliver(events.FileDeleted{Title: title.ID, Episodes: []domain.EpisodeRef{}, Reason: reason})

		if h.view(title.ID).Monitored != monitored {
			t.Errorf("%s: movie monitored = %v, want %v", reason, !monitored, monitored)
		}
	}
}

func TestARemovedRootFolderUnmonitorsOnlyTheEpisodesOfItsFiles(t *testing.T) {
	h := newHarness(t)
	title := addSeries(t, h, seriesRequest(profileP, domain.ScopeAllSeasons), airedSeasons()...)
	episodes := h.episodes(title.ID)
	gone := episodes[slices.IndexFunc(episodes, monitored)]

	h.deliver(events.FileDeleted{
		Title: title.ID, Episodes: []domain.EpisodeRef{{Episode: gone.ID}}, Reason: events.DeleteRootFolderRemoved,
	})

	changed := h.app.Events[events.MonitoringChanged]()
	if len(changed) != 1 || !slices.Equal(changed[0].Removed, []domain.EpisodeID{gone.ID}) {
		t.Errorf("MonitoringChanged = %+v, want only %s removed", changed, gone.ID)
	}
	if !h.view(title.ID).Monitored {
		t.Error("series unmonitored, want only the episode")
	}
}
