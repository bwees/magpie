package activity

import (
	"net/http"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	subtitlesapi "magpie/internal/subtitles/api"
	transcodeapi "magpie/internal/transcode/api"
)

const otherMovieName = "Arrival"

func historyTypes(entries []HistoryEntryResponse) []string {
	types := make([]string, 0, len(entries))
	for _, e := range entries {
		types = append(types, e.Type)
	}
	return types
}

func TestHistoryFiltersByCategoryAndTitleSearch(t *testing.T) {
	h := newHarness(t)
	dune, arrival := h.movie(), domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(catalogapi.Title{ID: arrival, Kind: domain.MediaKindMovie, Name: otherMovieName})
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(dune, domain.MediaKindMovie))
	h.deliver(titleAdded(arrival, domain.MediaKindMovie))
	h.deliver(acquisitionapi.ReleaseGrabbed{Download: download, Title: dune, Release: releaseName})
	h.deliver(subtitlesapi.SubtitleAdded{MediaFile: domain.NewID[domain.MediaFileID](), Title: dune, Language: "en"})
	h.deliver(transcodeapi.AgentOnline{Agent: domain.NewID[domain.AgentID](), Hostname: "gpu-1"})
	admin := h.serve(&domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})

	grabs := get[[]HistoryEntryResponse](t, admin, "/api/activity/history?category=GRABS_IMPORTS", http.StatusOK)
	if got := historyTypes(grabs); len(got) != 1 || got[0] != acquisitionapi.TypeReleaseGrabbed {
		t.Errorf("grabs = %v, want only the grab", got)
	}
	subs := get[[]HistoryEntryResponse](t, admin, "/api/activity/history?category=SUBTITLES", http.StatusOK)
	if got := historyTypes(subs); len(got) != 1 || got[0] != subtitlesapi.TypeSubtitleAdded {
		t.Errorf("subtitles = %v, want only the subtitle", got)
	}
	system := get[[]HistoryEntryResponse](t, admin, "/api/activity/history?category=SYSTEM", http.StatusOK)
	if got := historyTypes(system); len(got) != 3 || got[0] != transcodeapi.TypeAgentOnline {
		t.Errorf("system = %v, want the agent row and the two titles added", got)
	}
	if system[0].Topic == "" || system[0].TopicName != "gpu-1" {
		t.Errorf("agent row = %+v, want its topic and host name", system[0])
	}
	found := get[[]HistoryEntryResponse](t, admin, "/api/activity/history?q=arri", http.StatusOK)
	if len(found) != 1 || found[0].TitleName != otherMovieName {
		t.Errorf("search = %+v, want only Arrival", found)
	}
	get[any](t, admin, "/api/activity/history?category=NOPE", http.StatusUnprocessableEntity)
}

func TestHistoryHidesDownloadRemovals(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	download := domain.NewID[domain.DownloadID]()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(acquisitionapi.DownloadRemoved{Download: download, Title: title})
	admin := h.serve(&domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})

	for _, e := range get[[]HistoryEntryResponse](t, admin, "/api/activity/history", http.StatusOK) {
		if e.Type == acquisitionapi.TypeDownloadRemoved {
			t.Errorf("history shows %s", e.Type)
		}
	}
}

func TestDownloadRemovalHasALabelOnTheTitleTimeline(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(acquisitionapi.DownloadRemoved{Download: domain.NewID[domain.DownloadID](), Title: title})

	newest := h.timeline(title)[0]
	if newest.Type != acquisitionapi.TypeDownloadRemoved || newest.Text == acquisitionapi.TypeDownloadRemoved {
		t.Errorf("newest entry = %s %q, want a readable label for the removal", newest.Type, newest.Text)
	}
}

func TestHistorySearchIgnoresTheCaseOfAccentedLetters(t *testing.T) {
	h := newHarness(t)
	title := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(catalogapi.Title{ID: title, Kind: domain.MediaKindMovie, Name: "Émile"})
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	admin := h.serve(&domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})

	if found := get[[]HistoryEntryResponse](t, admin, "/api/activity/history?q=%C3%A9mile", http.StatusOK); len(found) != 1 {
		t.Errorf("search = %+v, want the title added", found)
	}
}
