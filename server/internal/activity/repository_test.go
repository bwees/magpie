package activity

import (
	"slices"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	identityapi "magpie/internal/identity/api"
	libraryapi "magpie/internal/library/api"
	platformapi "magpie/internal/platform/api"
	requestsapi "magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"
	transcodeapi "magpie/internal/transcode/api"
)

func TestEachRecordedEventHasADescription(t *testing.T) {
	for _, m := range slices.Concat(
		platformapi.Messages(), identityapi.Messages(), catalogapi.Messages(), requestsapi.Messages(), libraryapi.Messages(),
		acquisitionapi.Messages(), subtitlesapi.Messages(), transcodeapi.Messages(), api.Messages(),
	) {
		if _, described := describers[m.Type()]; described != m.Recorded() {
			t.Errorf("%s: recorded %v, described %v", m.Type(), m.Recorded(), described)
		}
	}
}

func TestEventsThatAreNotRecordedLeaveNoHistory(t *testing.T) {
	h := newHarness(t)
	h.deliver(acquisitionapi.DownloadProgressed{Download: domain.NewID[domain.DownloadID]()})
	h.deliver(api.AttentionChanged{Kind: api.AttentionServiceDown})
	if got := h.history(); len(got) != 0 {
		t.Errorf("history = %+v, want nothing", got)
	}
}
