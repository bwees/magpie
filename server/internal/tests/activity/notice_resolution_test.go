package activity_test

import (
	"context"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
)

func TestAgentOfflineNoticeNamesTheAgentAndResolvesWhenItReturns(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	h.putAgent(agent, agentHostname)
	h.deliver(events.AgentOffline{Agent: agent})

	notices := h.notifications(admin)
	if len(notices) != 1 || notices[0].Title != agentHostname+" offline" || notices[0].ResolvedAt != nil {
		t.Fatalf("notices = %+v, want one open notice naming %s", notices, agentHostname)
	}

	h.deliver(events.AgentOnline{Agent: agent})

	notices, unread, err := h.service.Notifications(context.Background(), admin.User, false, domain.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if notices[0].ResolvedAt == nil || unread != 0 {
		t.Errorf("notice = %+v with %d unread, want it resolved and not unread", notices[0], unread)
	}
}

func TestRecoveryAfterADismissalResolvesTheNoticeAndTellsTheBell(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	h.dismissOnly()
	h.attentionChanges()

	h.deliver(events.AgentOnline{Agent: agent})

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
	h.subscribe(admin, events.KindDownloadFailed)

	h.deliver(events.DownloadFailed{Download: domain.NewID[domain.DownloadID](), Title: title, Reason: "stalled"})

	if notices := h.notifications(admin); len(notices) != 0 {
		t.Errorf("bell = %+v, want nothing for a retried download", notices)
	}
	if sends := h.sends(); len(sends) != 1 {
		t.Errorf("sends = %+v, want the subscribed URL still told", sends)
	}
}

func TestRequestNoticeNamesTheKindBeforeTheCatalogKnowsTheTitle(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	maya := h.requester("maya")

	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), User: maya.User, Kind: domain.MediaKindMovie, Tmdb: 101})

	if notices := h.notifications(admin); len(notices) != 1 || notices[0].Title != "maya requested a movie" {
		t.Errorf("notices = %+v, want \"maya requested a movie\"", notices)
	}
}
