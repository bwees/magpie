package activity_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"
)

const (
	attentionPath = "/api/activity/attention"
	agentHostname = "basement-gpu"
	failReason    = "output failed verification"
)

func itemPath(id, action string) string {
	return attentionPath + "/" + id + "/" + action
}

func adminOf() *domain.Principal {
	return &domain.Principal{User: domain.NewID[domain.UserID](), Admin: true}
}

func TestDismissHidesOneProblemAndRestoreBringsItBack(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	admin := h.serve(adminOf())
	offline := h.visible()[0]
	h.attentionChanges()

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "dismiss"), nil, http.StatusNoContent)

	assertOpenKinds(t, h.visible(), domain.AttentionRequestPending)
	if changes := h.attentionChanges(); len(changes) != 1 || changes[0].Item != offline.ID || changes[0].Open {
		t.Errorf("changes = %+v, want the agent item hidden", changes)
	}

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "restore"), nil, http.StatusNoContent)

	assertOpenKinds(t, h.visible(), domain.AttentionAgentOffline, domain.AttentionRequestPending)
}

func TestRequestsAndIssuesCannotBeDismissedOrMuted(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	h.deliver(events.IssueReported{Issue: domain.NewID[domain.IssueID](), Title: title, Kind: domain.IssueKindAudio})
	admin := h.serve(adminOf())

	for _, item := range h.visible() {
		if item.Dismissible() || item.Mutable() {
			t.Errorf("%s: dismissible %v, mutable %v, want neither", item.Kind, item.Dismissible(), item.Mutable())
		}
		call[any](t, admin, http.MethodPost, itemPath(item.ID, "dismiss"), nil, http.StatusConflict)
		call[any](t, admin, http.MethodPost, itemPath(item.ID, "mute"), nil, http.StatusConflict)
	}
	assertOpenKinds(t, h.visible(), domain.AttentionRequestPending, domain.AttentionIssueOpen)
}

func TestSnoozeHidesAnItemUntilItEnds(t *testing.T) {
	h := newHarness(t)
	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	item := h.only(h.visible())

	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath(item.ID, "snooze"), dtos.SnoozeAttentionRequest{Length: domain.SnoozeDay}, http.StatusNoContent)

	if items := h.visible(); len(items) != 0 {
		t.Errorf("visible = %+v, want the snoozed request hidden", items)
	}
	h.app.Advance(services.Day + time.Minute)
	h.only(h.visible())
}

func TestSnoozeRejectsAnUnknownLength(t *testing.T) {
	h := newHarness(t)
	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	item := h.only(h.visible())

	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath(item.ID, "snooze"), dtos.SnoozeAttentionRequest{Length: "YEAR"}, http.StatusUnprocessableEntity)
}

func TestMuteHidesTheTitlesProblemsAndRestoreUnmutes(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := movieWithFile(h, title)
	h.deliver(events.JobFailed{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFile: file, Reason: failReason, Final: true})
	h.deliver(events.AgentOffline{Agent: domain.NewID[domain.AgentID]()})
	admin := h.serve(adminOf())
	var failed, offline domain.AttentionItem
	for _, item := range h.visible() {
		switch item.Kind {
		case domain.AttentionTranscodeFailed:
			failed = item
		case domain.AttentionAgentOffline:
			offline = item
		}
	}

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "mute"), nil, http.StatusConflict)
	call[any](t, admin, http.MethodPost, itemPath(failed.ID, "mute"), nil, http.StatusNoContent)
	assertOpenKinds(t, h.visible(), domain.AttentionAgentOffline)

	call[any](t, admin, http.MethodPost, itemPath(failed.ID, "restore"), nil, http.StatusNoContent)
	assertOpenKinds(t, h.visible(), domain.AttentionTranscodeFailed, domain.AttentionAgentOffline)
}

func TestUnknownItemIsNotFound(t *testing.T) {
	h := newHarness(t)
	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath("nope", "dismiss"), nil, http.StatusNotFound)
}

func TestOnlyAdminsChangeAttention(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(events.AgentOffline{Agent: domain.NewID[domain.AgentID]()})
	item := h.only(h.visible())

	call[any](t, h.serve(requesterOf(h, title)), http.MethodPost, itemPath(item.ID, "dismiss"), nil, http.StatusForbidden)
	h.only(h.visible())
}

func TestIssueActionMatchesItsKind(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 2})
	want := map[string]string{
		domain.IssueKindSubtitle: domain.ActionRerunSubtitles,
		domain.IssueKindAudio:    domain.ActionRegrab,
		domain.IssueKindVideo:    domain.ActionRegrab,
		domain.IssueKindOther:    domain.ActionOpenIssue,
	}
	for kind, action := range want {
		h.deliver(events.IssueReported{Issue: domain.NewID[domain.IssueID](), Title: title, Episode: &episodes[0], Kind: kind})
		items := h.visible()
		item := items[len(items)-1]
		if item.Action != action || item.Scope != "S01E02" {
			t.Errorf("%s issue: action %s, scope %q, want %s on S01E02", kind, item.Action, item.Scope, action)
		}
	}
}

func TestAgentOfflineIsWatchedThenNeedsYouAndNamesTheAgent(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.putAgent(agent, agentHostname)
	h.deliver(events.AgentOffline{Agent: agent})

	item := h.only(h.visible())
	if item.Tier != domain.TierWatching || item.Subject != agentHostname || item.Action != domain.ActionViewAgent {
		t.Errorf("item = %+v, want a watched item about %s", item, agentHostname)
	}
	h.app.Advance(services.WatchFor[domain.CauseAgentOffline] + time.Minute)
	if item := h.only(h.visible()); item.Tier != domain.TierNeedsYou {
		t.Errorf("tier after the wait = %s, want %s", item.Tier, domain.TierNeedsYou)
	}
}

func TestPipelineFailureCountsItsEpisodes(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 1}, [2]int{1, 2})
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	for _, episode := range episodes {
		download := domain.NewID[domain.DownloadID]()
		h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Episodes: []domain.EpisodeID{episode}, Release: releaseName})
		h.deliver(events.ImportFailed{Download: download, Reason: failReason})
	}

	scopes := map[string]string{}
	for _, item := range h.visible() {
		scopes[item.Kind] = item.Scope
	}
	if scope, ok := scopes[domain.AttentionPipelineFailed]; !ok || scope != "2 episodes" {
		t.Errorf("pipeline item scope = %q (open %v), want 2 episodes", scope, ok)
	}
}

func TestImportFailureOpensAnImportItemUntilItIsRemoved(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 3})
	download := domain.NewID[domain.DownloadID]()
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Episodes: episodes, Release: releaseName})
	h.deliver(events.ImportFailed{Download: download, Reason: failReason, Manual: true})

	var stopped *domain.AttentionItem
	for _, item := range h.visible() {
		if item.Kind == domain.AttentionImportStopped {
			stopped = &item
		}
	}
	if stopped == nil || stopped.Action != domain.ActionMapFiles || stopped.Scope != "S01E03" || stopped.Title == nil || *stopped.Title != title {
		t.Fatalf("import item = %+v, want Map files on S01E03 of the title", stopped)
	}

	h.deliver(events.ImportRemoved{Download: download, Title: title})
	for _, item := range h.visible() {
		if item.Kind == domain.AttentionImportStopped {
			t.Errorf("import item still open: %+v", item)
		}
	}
}

func TestFinalWhisperFailureOpensAGPUJobItemWithItsJob(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := movieWithFile(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(events.JobFailed{Job: job, Kind: domain.JobKindWhisper, MediaFile: file, Reason: failReason, Final: false})
	if items := h.visible(); len(items) != 0 {
		t.Fatalf("a failure Magpie retries opened %+v", items)
	}

	h.deliver(events.JobFailed{Job: job, Kind: domain.JobKindWhisper, MediaFile: file, Reason: failReason, Final: true})

	item := h.only(h.visible())
	if item.Kind != domain.AttentionGPUJobFailed || item.Job == nil || *item.Job != job || item.Action != domain.ActionRetry || item.Tier != domain.TierNeedsYou {
		t.Errorf("item = %+v, want a GPU job item for %s", item, job)
	}
	h.deliver(events.JobQueued{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindWhisper, MediaFile: file, Title: title})
	if items := h.visible(); len(items) != 0 {
		t.Errorf("a queued retry left %+v open", items)
	}
}

func TestResolvedListsItemsThatClearedOnTheirOwn(t *testing.T) {
	h := newHarness(t)
	agent, other := domain.NewID[domain.AgentID](), domain.NewID[domain.AgentID]()
	since := h.ago(time.Minute)
	h.deliver(events.AgentOffline{Agent: agent})
	h.deliver(events.AgentOffline{Agent: other})
	h.deliver(events.AgentOnline{Agent: agent})
	if err := h.service.DismissAttention(context.Background(), h.only(h.visible()).ID); err != nil {
		t.Fatal(err)
	}

	resolved := get[[]dtos.AttentionItemResponse](t, h.serve(adminOf()), attentionPath+"/resolved?since="+since.Format(time.RFC3339), http.StatusOK)

	if len(resolved) != 1 || resolved[0].Ref != string(agent) || resolved[0].ResolvedAt == nil {
		t.Errorf("resolved = %+v, want only the agent that came back", resolved)
	}
}

func TestDismissedItemOpensAgainOnItsNextEvent(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	if err := h.service.DismissAttention(context.Background(), h.only(h.visible()).ID); err != nil {
		t.Fatal(err)
	}
	h.deliver(events.AgentOnline{Agent: agent})
	h.deliver(events.AgentOffline{Agent: agent})

	assertOpenKinds(t, h.visible(), domain.AttentionAgentOffline)
}

func TestUndoKeepsADismissedItemClosedAfterItsProblemCleared(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	id := h.only(h.visible()).ID
	if err := h.service.DismissAttention(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	h.deliver(events.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(id)
}

func TestRecoveryClearsTwoDismissedItemsOfOneProblem(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	first := h.dismissOnly()
	h.deliver(events.AgentOffline{Agent: agent})
	h.dismissOnly()

	h.deliver(events.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(first)
}

func TestUndoKeepsAnOlderDismissedItemClosedAfterANewerItemCleared(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(events.AgentOffline{Agent: agent})
	first := h.dismissOnly()
	h.deliver(events.AgentOffline{Agent: agent})

	h.deliver(events.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(first)
}
