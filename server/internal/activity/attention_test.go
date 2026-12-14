package activity

import (
	"context"
	"net/http"
	"testing"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/bus"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"
)

const (
	attentionPath = "/api/activity/attention"
	agentHostname = "basement-gpu"
	failReason    = "output failed verification"
)

func itemPath(id, action string) string {
	return attentionPath + "/" + id + "/" + action
}

// visible returns what the service shows: open, not snoozed, not muted, with tiers.
func (h *harness) visible() []api.AttentionItem {
	h.t.Helper()
	items, err := h.service.Attention(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return items
}

// at makes the service's clock read now + d.
func (h *harness) at(d time.Duration) {
	h.service.now = func() time.Time { return time.Now().Add(d) }
}

func (h *harness) only(items []api.AttentionItem) api.AttentionItem {
	h.t.Helper()
	if len(items) != 1 {
		h.t.Fatalf("items = %+v, want one", items)
	}
	return items[0]
}

func adminOf() *domain.Principal {
	return &domain.Principal{User: domain.NewID[domain.UserID](), Admin: true}
}

func TestDismissHidesOneProblemAndRestoreBringsItBack(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	h.deliver(requestsapi.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	admin := h.serve(adminOf())
	offline := h.visible()[0]
	h.attentionChanges()

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "dismiss"), nil, http.StatusNoContent)

	assertOpenKinds(t, h.visible(), api.AttentionRequestPending)
	if changes := h.attentionChanges(); len(changes) != 1 || changes[0].Item != offline.ID || changes[0].Open {
		t.Errorf("changes = %+v, want the agent item hidden", changes)
	}

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "restore"), nil, http.StatusNoContent)

	assertOpenKinds(t, h.visible(), api.AttentionAgentOffline, api.AttentionRequestPending)
}

func TestRequestsAndIssuesCannotBeDismissedOrMuted(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(requestsapi.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	h.deliver(requestsapi.IssueReported{Issue: domain.NewID[domain.IssueID](), Title: title, Kind: requestsapi.IssueKindAudio})
	admin := h.serve(adminOf())

	for _, item := range h.visible() {
		if item.Dismissible() || item.Mutable() {
			t.Errorf("%s: dismissible %v, mutable %v, want neither", item.Kind, item.Dismissible(), item.Mutable())
		}
		call[any](t, admin, http.MethodPost, itemPath(item.ID, "dismiss"), nil, http.StatusConflict)
		call[any](t, admin, http.MethodPost, itemPath(item.ID, "mute"), nil, http.StatusConflict)
	}
	assertOpenKinds(t, h.visible(), api.AttentionRequestPending, api.AttentionIssueOpen)
}

func TestSnoozeHidesAnItemUntilItEnds(t *testing.T) {
	h := newHarness(t)
	h.deliver(requestsapi.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	item := h.only(h.visible())

	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath(item.ID, "snooze"), SnoozeAttentionRequest{Length: SnoozeDay}, http.StatusNoContent)

	if items := h.visible(); len(items) != 0 {
		t.Errorf("visible = %+v, want the snoozed request hidden", items)
	}
	h.at(day + time.Minute)
	h.only(h.visible())
}

func TestSnoozeRejectsAnUnknownLength(t *testing.T) {
	h := newHarness(t)
	h.deliver(requestsapi.RequestCreated{Request: domain.NewID[domain.RequestID](), Kind: domain.MediaKindMovie})
	item := h.only(h.visible())

	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath(item.ID, "snooze"), SnoozeAttentionRequest{Length: "YEAR"}, http.StatusBadRequest)
}

func TestMuteHidesTheTitlesProblemsAndRestoreUnmutes(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := movieWithFile(h, title)
	h.deliver(transcodeapi.JobFailed{Job: domain.NewID[domain.JobID](), Kind: transcodeapi.JobKindTranscode, MediaFile: file, Reason: failReason, Final: true})
	h.deliver(transcodeapi.AgentOffline{Agent: domain.NewID[domain.AgentID]()})
	admin := h.serve(adminOf())
	var failed, offline api.AttentionItem
	for _, item := range h.visible() {
		switch item.Kind {
		case api.AttentionTranscodeFailed:
			failed = item
		case api.AttentionAgentOffline:
			offline = item
		}
	}

	call[any](t, admin, http.MethodPost, itemPath(offline.ID, "mute"), nil, http.StatusConflict)
	call[any](t, admin, http.MethodPost, itemPath(failed.ID, "mute"), nil, http.StatusNoContent)
	assertOpenKinds(t, h.visible(), api.AttentionAgentOffline)

	call[any](t, admin, http.MethodPost, itemPath(failed.ID, "restore"), nil, http.StatusNoContent)
	assertOpenKinds(t, h.visible(), api.AttentionTranscodeFailed, api.AttentionAgentOffline)
}

func TestUnknownItemIsNotFound(t *testing.T) {
	h := newHarness(t)
	call[any](t, h.serve(adminOf()), http.MethodPost, itemPath("nope", "dismiss"), nil, http.StatusNotFound)
}

func TestOnlyAdminsChangeAttention(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(transcodeapi.AgentOffline{Agent: domain.NewID[domain.AgentID]()})
	item := h.only(h.visible())

	call[any](t, h.serve(requesterOf(h, title)), http.MethodPost, itemPath(item.ID, "dismiss"), nil, http.StatusForbidden)
	h.only(h.visible())
}

func TestIssueActionMatchesItsKind(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 2})
	want := map[string]string{
		requestsapi.IssueKindSubtitle: api.ActionRerunSubtitles,
		requestsapi.IssueKindAudio:    api.ActionRegrab,
		requestsapi.IssueKindVideo:    api.ActionRegrab,
		requestsapi.IssueKindOther:    api.ActionOpenIssue,
	}
	for kind, action := range want {
		h.deliver(requestsapi.IssueReported{Issue: domain.NewID[domain.IssueID](), Title: title, Episode: &episodes[0], Kind: kind})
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
	h.transcode.PutAgent(transcodeapi.Agent{ID: agent, Hostname: agentHostname})
	h.deliver(transcodeapi.AgentOffline{Agent: agent})

	item := h.only(h.visible())
	if item.Tier != api.TierWatching || item.Subject != agentHostname || item.Action != api.ActionViewAgent {
		t.Errorf("item = %+v, want a watched item about %s", item, agentHostname)
	}
	h.at(watchFor[api.CauseAgentOffline] + time.Minute)
	if item := h.only(h.visible()); item.Tier != api.TierNeedsYou {
		t.Errorf("tier after the wait = %s, want %s", item.Tier, api.TierNeedsYou)
	}
}

func TestPipelineFailureCountsItsEpisodes(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 1}, [2]int{1, 2})
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	for _, episode := range episodes {
		download := domain.NewID[domain.DownloadID]()
		h.deliver(acquisitionapi.ReleaseGrabbed{Download: download, Title: title, Episodes: []domain.EpisodeID{episode}, Release: releaseName})
		h.deliver(libraryapi.ImportFailed{Download: download, Reason: failReason})
	}

	scopes := map[string]string{}
	for _, item := range h.visible() {
		scopes[item.Kind] = item.Scope
	}
	if scope, ok := scopes[api.AttentionPipelineFailed]; !ok || scope != "2 episodes" {
		t.Errorf("pipeline item scope = %q (open %v), want 2 episodes", scope, ok)
	}
}

func TestImportFailureOpensAnImportItemUntilItIsRemoved(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series([2]int{1, 3})
	download := domain.NewID[domain.DownloadID]()
	h.deliver(acquisitionapi.ReleaseGrabbed{Download: download, Title: title, Episodes: episodes, Release: releaseName})
	h.deliver(libraryapi.ImportFailed{Download: download, Reason: failReason, Manual: true})

	var stopped *api.AttentionItem
	for _, item := range h.visible() {
		if item.Kind == api.AttentionImportStopped {
			stopped = &item
		}
	}
	if stopped == nil || stopped.Action != api.ActionMapFiles || stopped.Scope != "S01E03" || stopped.Title == nil || *stopped.Title != title {
		t.Fatalf("import item = %+v, want Map files on S01E03 of the title", stopped)
	}

	h.deliver(libraryapi.ImportRemoved{Download: download, Title: title})
	for _, item := range h.visible() {
		if item.Kind == api.AttentionImportStopped {
			t.Errorf("import item still open: %+v", item)
		}
	}
}

func TestFinalWhisperFailureOpensAGPUJobItemWithItsJob(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := movieWithFile(h, title)
	job := domain.NewID[domain.JobID]()
	h.deliver(transcodeapi.JobFailed{Job: job, Kind: transcodeapi.JobKindWhisper, MediaFile: file, Reason: failReason, Final: false})
	if items := h.visible(); len(items) != 0 {
		t.Fatalf("a failure Magpie retries opened %+v", items)
	}

	h.deliver(transcodeapi.JobFailed{Job: job, Kind: transcodeapi.JobKindWhisper, MediaFile: file, Reason: failReason, Final: true})

	item := h.only(h.visible())
	if item.Kind != api.AttentionGPUJobFailed || item.Job == nil || *item.Job != job || item.Action != api.ActionRetry || item.Tier != api.TierNeedsYou {
		t.Errorf("item = %+v, want a GPU job item for %s", item, job)
	}
	h.deliver(transcodeapi.JobQueued{Job: domain.NewID[domain.JobID](), Kind: transcodeapi.JobKindWhisper, MediaFile: file, Title: title})
	if items := h.visible(); len(items) != 0 {
		t.Errorf("a queued retry left %+v open", items)
	}
}

func TestResolvedListsItemsThatClearedOnTheirOwn(t *testing.T) {
	h := newHarness(t)
	agent, other := domain.NewID[domain.AgentID](), domain.NewID[domain.AgentID]()
	since := time.Now().Add(-time.Minute)
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	h.deliver(transcodeapi.AgentOffline{Agent: other})
	h.deliver(transcodeapi.AgentOnline{Agent: agent})
	if err := h.service.DismissAttention(context.Background(), h.only(h.visible()).ID); err != nil {
		t.Fatal(err)
	}

	resolved := get[[]AttentionItemResponse](t, h.serve(adminOf()), attentionPath+"/resolved?since="+since.UTC().Format(time.RFC3339), http.StatusOK)

	if len(resolved) != 1 || resolved[0].Ref != string(agent) || resolved[0].ResolvedAt == nil {
		t.Errorf("resolved = %+v, want only the agent that came back", resolved)
	}
}

func TestDismissedItemOpensAgainOnItsNextEvent(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	if err := h.service.DismissAttention(context.Background(), h.only(h.visible()).ID); err != nil {
		t.Fatal(err)
	}
	h.deliver(transcodeapi.AgentOnline{Agent: agent})
	h.deliver(transcodeapi.AgentOffline{Agent: agent})

	assertOpenKinds(t, h.visible(), api.AttentionAgentOffline)
}

func TestUndoKeepsADismissedItemClosedAfterItsProblemCleared(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	id := h.only(h.visible()).ID
	if err := h.service.DismissAttention(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	h.deliver(transcodeapi.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(id)
}

// dismissOnly dismisses the only visible item and returns its ID.
func (h *harness) dismissOnly() string {
	h.t.Helper()
	id := h.only(h.visible()).ID
	if err := h.service.DismissAttention(context.Background(), id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *harness) assertUndoShowsNothing(id string) {
	h.t.Helper()
	if err := h.service.RestoreAttention(context.Background(), id); err != nil {
		h.t.Fatal(err)
	}
	if items := h.visible(); len(items) != 0 {
		h.t.Errorf("undo brought back %+v, want nothing after the agent came back", items)
	}
}

func TestRecoveryClearsTwoDismissedItemsOfOneProblem(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	first := h.dismissOnly()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	h.dismissOnly()

	h.deliver(transcodeapi.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(first)
}

func TestUndoKeepsAnOlderDismissedItemClosedAfterANewerItemCleared(t *testing.T) {
	h := newHarness(t)
	agent := domain.NewID[domain.AgentID]()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})
	first := h.dismissOnly()
	h.deliver(transcodeapi.AgentOffline{Agent: agent})

	h.deliver(transcodeapi.AgentOnline{Agent: agent})

	h.assertUndoShowsNothing(first)
}

func TestALateNoticeAfterADismissedProblemClearedIsResolved(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("ada")
	agent := domain.NewID[domain.AgentID]()
	offline := bus.EventOf(transcodeapi.AgentOffline{Agent: agent})
	attention := NewAttentionHandler(h.service)
	h.handle(attention, offline)
	h.dismissOnly()
	h.handle(attention, bus.EventOf(transcodeapi.AgentOnline{Agent: agent}))
	h.handle(NewNotifyHandler(h.service), offline)

	if notices := h.notifications(admin); len(notices) != 1 || notices[0].ResolvedAt == nil {
		t.Errorf("notices = %+v, want the late notice resolved", notices)
	}
}
