package activity_test

import (
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/services"
)

func TestEachRecordedEventHasADescription(t *testing.T) {
	for _, m := range slices.Concat(
		events.Messages(), events.IdentityMessages(), events.CatalogMessages(), events.RequestMessages(), events.LibraryMessages(),
		events.AcquisitionMessages(), events.SubtitleMessages(), events.TranscodeMessages(), events.ActivityMessages(),
	) {
		if _, described := services.Describers[m.Type()]; described != m.Recorded() {
			t.Errorf("%s: recorded %v, described %v", m.Type(), m.Recorded(), described)
		}
	}
}

func TestEventsThatAreNotRecordedLeaveNoHistory(t *testing.T) {
	h := newHarness(t)
	h.deliver(events.DownloadProgressed{Download: domain.NewID[domain.DownloadID]()})
	h.deliver(events.AttentionChanged{Kind: domain.AttentionServiceDown})
	if got := h.history(); len(got) != 0 {
		t.Errorf("history = %+v, want nothing", got)
	}
}
