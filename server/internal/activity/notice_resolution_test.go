package activity

import (
	"context"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	"magpie/internal/platform/bus"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"

	"gorm.io/gorm"
)

func TestAgentOfflineNoticeNamesTheAgentAndResolvesWhenItReturns(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	h.transcode.PutAgent(transcodeapi.Agent{ID: agent, Hostname: agentHostname})
	h.deliver(transcodeapi.AgentOffline{Agent: agent})

	notices := h.notifications(admin)
	if len(notices) != 1 || notices[0].Title != agentHostname+" offline" || notices[0].ResolvedAt != nil {
		t.Fatalf("notices = %+v, want one open notice naming %s", notices, agentHostname)
	}

	h.deliver(transcodeapi.AgentOnline{Agent: agent})

	notices, unread, err := h.service.Notifications(context.Background(), admin.User, false, api.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if notices[0].ResolvedAt == nil || unread != 0 {
		t.Errorf("notice = %+v with %d unread, want it resolved and not unread", notices[0], unread)
	}
}

func (h *harness) handle(handler bus.Handler, ev bus.Event) {
	h.t.Helper()
	err := h.db.Write(context.Background(), func(tx *gorm.DB) error { return handler.Handle(context.Background(), tx, ev) })
	if err != nil {
		h.t.Fatal(err)
	}
}

func TestNoticeWrittenAfterItsProblemClearedIsResolved(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	offline, online := bus.EventOf(transcodeapi.AgentOffline{Agent: agent}), bus.EventOf(transcodeapi.AgentOnline{Agent: agent})
	attention := NewAttentionHandler(h.service)
	h.handle(attention, offline)
	h.handle(attention, online)

	h.handle(NewNotifyHandler(h.service), offline)

	if notices := h.notifications(admin); len(notices) != 1 || notices[0].ResolvedAt == nil {
		t.Errorf("notices = %+v, want the late notice resolved", notices)
	}
}

func TestRecoveryAfterADismissalResolvesTheNoticeAndTellsTheBell(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	h.dismissOnly()
	h.attentionChanges()

	h.deliver(transcodeapi.AgentOnline{Agent: agent})

	if notices := h.notifications(admin); len(notices) != 1 || notices[0].ResolvedAt == nil {
		t.Errorf("notices = %+v, want the notice resolved", notices)
	}
	if changes := h.attentionChanges(); len(changes) != 1 || changes[0].Open {
		t.Errorf("changes = %+v, want one clear for the bell", changes)
	}
}

func TestDownloadFailuresMagpieRetriesStayOutOfTheBell(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	title := h.movie()
	h.subscribe(admin, api.KindDownloadFailed)

	h.deliver(acquisitionapi.DownloadFailed{Download: domain.NewID[domain.DownloadID](), Title: title, Reason: "stalled"})

	if notices := h.notifications(admin); len(notices) != 0 {
		t.Errorf("bell = %+v, want nothing for a retried download", notices)
	}
	if sends := h.jobs.sends(); len(sends) != 1 {
		t.Errorf("sends = %+v, want the subscribed URL still told", sends)
	}
}

func TestRequestNoticeNamesTheKindBeforeTheCatalogKnowsTheTitle(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	maya := h.requester("maya")

	h.deliver(requestsapi.RequestCreated{Request: domain.NewID[domain.RequestID](), User: maya.User, Kind: domain.MediaKindMovie, Tmdb: 101})

	if notices := h.notifications(admin); len(notices) != 1 || notices[0].Title != "maya requested a movie" {
		t.Errorf("notices = %+v, want \"maya requested a movie\"", notices)
	}
}
