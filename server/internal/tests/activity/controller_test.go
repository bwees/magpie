package activity_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"

	"github.com/bwees/gusset/gussettest"
)

func get[T any](t *testing.T, client *gussettest.Client, path string, wantStatus int) T {
	t.Helper()
	return call[T](t, client, http.MethodGet, path, nil, wantStatus)
}

func requesterOf(h *harness, title domain.TitleID) *domain.Principal {
	user := domain.NewID[domain.UserID]()
	h.requests.PutRequest(domain.Request{ID: domain.NewID[domain.RequestID](), User: user, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &title, Status: domain.StatusApproved})
	return &domain.Principal{User: user}
}

func TestRequestersSeeOnlyTitlesTheyRequested(t *testing.T) {
	h := newHarness(t)
	mine, theirs := h.movie(), h.movie()
	for _, title := range []domain.TitleID{mine, theirs} {
		h.deliver(titleAdded(title, domain.MediaKindMovie))
		h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Release: releaseName})
	}
	me := h.serve(requesterOf(h, mine))
	requesterOf(h, theirs)

	if rows := get[[]dtos.PipelineRowResponse](t, me, "/api/activity/pipeline?title="+string(mine), http.StatusOK); len(rows) != 1 {
		t.Errorf("own pipeline has %d rows, want 1", len(rows))
	}
	get[any](t, me, "/api/activity/pipeline?title="+string(theirs), http.StatusNotFound)
	get[any](t, me, "/api/activity/timeline?title="+string(theirs), http.StatusNotFound)

	stages := get[[]dtos.PipelineRowResponse](t, me, fmt.Sprintf("/api/activity/pipeline?titles=%s&titles=%s", mine, theirs), http.StatusOK)
	if len(stages) != 1 || stages[0].TitleID != mine {
		t.Errorf("stages = %+v, want only the requested title", stages)
	}
	active := get[[]dtos.PipelineRowResponse](t, me, "/api/activity/pipeline?active=true", http.StatusOK)
	if len(active) != 1 || active[0].Stage != domain.StageDownloading {
		t.Errorf("active = %+v, want the requested title downloading", active)
	}

	timeline := get[[]dtos.TimelineEntryResponse](t, me, "/api/activity/timeline?title="+string(mine), http.StatusOK)
	if len(timeline) != 2 || timeline[0].Detail != "" {
		t.Errorf("timeline = %+v, want 2 entries without release names", timeline)
	}
}

func TestAdminsSeeEverythingAndOnlyAdminsSeeHistoryAndAttention(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Release: releaseName})
	admin := h.serve(&domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})
	requester := h.serve(requesterOf(h, title))

	timeline := get[[]dtos.TimelineEntryResponse](t, admin, "/api/activity/timeline?title="+string(title), http.StatusOK)
	if len(timeline) != 2 || timeline[0].Detail != releaseName {
		t.Errorf("timeline = %+v, want the release name on the grab", timeline)
	}
	history := get[[]dtos.HistoryEntryResponse](t, admin, "/api/activity/history", http.StatusOK)
	if len(history) != 2 || history[0].TitleName != movieName {
		t.Errorf("history = %+v, want 2 entries naming the title", history)
	}
	get[[]dtos.AttentionItemResponse](t, admin, "/api/activity/attention", http.StatusOK)

	get[any](t, requester, "/api/activity/history", http.StatusForbidden)
	get[any](t, requester, "/api/activity/attention", http.StatusForbidden)
	get[any](t, h.serve(nil), "/api/activity/timeline?title="+string(title), http.StatusUnauthorized)
}

func TestPageLimitIsCapped(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	for range domain.MaxPageLimit + 1 {
		h.deliver(events.SearchStarted{Search: domain.NewID[domain.SearchID](), Title: title})
	}
	admin := h.serve(&domain.Principal{Admin: true})

	for limit, want := range map[string]int{"0": domain.DefaultPageLimit, "500": domain.MaxPageLimit, "3": 3} {
		path := "/api/activity/timeline?" + url.Values{"title": {string(title)}, "limit": {limit}}.Encode()
		if got := get[[]dtos.TimelineEntryResponse](t, admin, path, http.StatusOK); len(got) != want {
			t.Errorf("limit %q returned %d entries, want %d", limit, len(got), want)
		}
	}
}

func TestRecentPipelineListsTitlesByLatestChangeForWhoMaySeeThem(t *testing.T) {
	h := newHarness(t)
	first, second, third := h.movie(), h.movie(), h.movie()
	for _, title := range []domain.TitleID{first, second, third} {
		h.deliver(titleAdded(title, domain.MediaKindMovie))
	}
	h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: first, Release: releaseName})

	titlesOf := func(rows []dtos.PipelineRowResponse) []domain.TitleID {
		out := make([]domain.TitleID, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.TitleID)
		}
		return out
	}
	admin := h.serve(&domain.Principal{Admin: true})
	got := titlesOf(get[[]dtos.PipelineRowResponse](t, admin, "/api/activity/pipeline?recent=true", http.StatusOK))
	if want := []domain.TitleID{first, third, second}; !slices.Equal(got, want) {
		t.Errorf("recent = %v, want %v", got, want)
	}

	requester := requesterOf(h, second)
	got = titlesOf(get[[]dtos.PipelineRowResponse](t, h.serve(requester), "/api/activity/pipeline?recent=true", http.StatusOK))
	if want := []domain.TitleID{second}; !slices.Equal(got, want) {
		t.Errorf("requester's recent = %v, want %v", got, want)
	}
}

func TestBadQueriesAreRejected(t *testing.T) {
	h := newHarness(t)
	admin := h.serve(&domain.Principal{Admin: true})
	for _, path := range []string{
		"/api/activity/pipeline",
		"/api/activity/pipeline?title=a&active=true",
		"/api/activity/pipeline?active=true&recent=true",
		"/api/activity/timeline",
		"/api/activity/timeline?title=a&before=yesterday",
		"/api/activity/history?severity=LOUD",
		"/api/activity/attention/resolved",
	} {
		get[any](t, admin, path, http.StatusUnprocessableEntity)
	}
}
