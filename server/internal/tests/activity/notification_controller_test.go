package activity_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/patch"
)

const urlsPath = "/api/activity/notification-urls"

func call[T any](t *testing.T, client *gussettest.Client, method, path string, in any, wantStatus int) T {
	t.Helper()
	rec := client.Do(method, path, in)
	var out T
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, wantStatus)
	}
	if rec.Code < http.StatusMultipleChoices && rec.Code != http.StatusNoContent {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Seed 12.
func TestRequesterCannotSubscribeToAdminKinds(t *testing.T) {
	h := newHarness(t)
	user := h.requester("alice")
	me := h.serve(&user)

	call[any](t, me, http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL, Kinds: patch.Set([]string{events.KindImportFailed})}, http.StatusUnprocessableEntity)

	added := call[dtos.NotificationURLResponse](t, me, http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL, Kinds: patch.Set([]string{events.KindRequestAvailable})}, http.StatusCreated)
	call[any](t, me, http.MethodPatch, urlsPath+"/"+added.ID, dtos.NotificationURLChangeRequest{Kinds: []string{events.KindGrabbed}}, http.StatusUnprocessableEntity)
}

func TestANewURLWithoutKindsStartsWithTheDefaultKinds(t *testing.T) {
	h := newHarness(t)
	admin, requester := h.admin("admin"), h.requester("alice")

	adminURL := call[dtos.NotificationURLResponse](t, h.serve(&admin), http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL}, http.StatusCreated)
	wantAdmin := []string{
		events.KindRequestPending, events.KindIssueReported, events.KindImportFailed, events.KindDownloadFailed,
		events.KindTranscodeFailed, events.KindServiceUnreachable, events.KindAgentOffline,
	}
	if !slices.Equal(adminURL.Kinds, wantAdmin) {
		t.Errorf("admin URL kinds = %v, want the 7 needs-attention kinds %v", adminURL.Kinds, wantAdmin)
	}

	requesterURL := call[dtos.NotificationURLResponse](t, h.serve(&requester), http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL}, http.StatusCreated)
	wantRequester := []string{
		events.KindRequestApproved, events.KindRequestDeclined, events.KindRequestAvailable, events.KindIssueReply, events.KindIssueResolved,
	}
	if !slices.Equal(requesterURL.Kinds, wantRequester) {
		t.Errorf("requester URL kinds = %v, want all own request kinds %v", requesterURL.Kinds, wantRequester)
	}

	explicit := call[dtos.NotificationURLResponse](t, h.serve(&admin), http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL, Kinds: patch.Set([]string{})}, http.StatusCreated)
	if len(explicit.Kinds) != 0 {
		t.Errorf("explicit empty kinds = %v, want none", explicit.Kinds)
	}

	kinds := get[[]dtos.NotificationKindResponse](t, h.serve(&admin), "/api/activity/notification-kinds", http.StatusOK)
	var defaults []string
	for _, kind := range kinds {
		if kind.Default {
			defaults = append(defaults, kind.Kind)
		}
	}
	if !slices.Equal(defaults, wantAdmin) {
		t.Errorf("kinds marked default = %v, want %v", defaults, wantAdmin)
	}
}

// Seed 15.
func TestInvalidURLIsRejectedAndNotStored(t *testing.T) {
	h := newHarness(t)
	user := h.requester("alice")
	me := h.serve(&user)

	call[any](t, me, http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: "gopher://nowhere"}, http.StatusUnprocessableEntity)

	if urls := get[[]dtos.NotificationURLResponse](t, me, urlsPath, http.StatusOK); len(urls) != 0 {
		t.Errorf("urls = %+v, want none stored", urls)
	}
}

// Seed 16.
func TestURLsAreMaskedAndOnlyTheirOwnerSeesThem(t *testing.T) {
	h := newHarness(t)
	owner, other := h.requester("alice"), h.admin("admin")
	me, them := h.serve(&owner), h.serve(&other)
	added := call[dtos.NotificationURLResponse](t, me, http.MethodPost, urlsPath, dtos.NotificationURLRequest{Label: "Phone", URL: ntfyURL}, http.StatusCreated)

	urls := get[[]dtos.NotificationURLResponse](t, me, urlsPath, http.StatusOK)
	if len(urls) != 1 || urls[0].MaskedURL != "ntfy://ntfy.sh…" || urls[0].Label != "Phone" {
		t.Fatalf("urls = %+v, want the masked URL", urls)
	}
	if strings.Contains(urls[0].MaskedURL, "secret") || strings.Contains(added.MaskedURL, "secret") {
		t.Errorf("the token leaked: %+v", urls[0])
	}

	if theirs := get[[]dtos.NotificationURLResponse](t, them, urlsPath, http.StatusOK); len(theirs) != 0 {
		t.Errorf("another user listed %+v", theirs)
	}
	path := urlsPath + "/" + added.ID
	call[any](t, them, http.MethodPatch, path, dtos.NotificationURLChangeRequest{Kinds: []string{}}, http.StatusNotFound)
	call[any](t, them, http.MethodPost, path+"/test", nil, http.StatusNotFound)
	call[any](t, them, http.MethodDelete, path, nil, http.StatusNotFound)

	call[any](t, me, http.MethodDelete, path, nil, http.StatusNoContent)
	if urls := get[[]dtos.NotificationURLResponse](t, me, urlsPath, http.StatusOK); len(urls) != 0 {
		t.Errorf("urls = %+v after delete", urls)
	}
}

func TestEditingAURLKeepsWhatIsLeftOut(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	me := h.serve(&admin)
	added := call[dtos.NotificationURLResponse](t, me, http.MethodPost, urlsPath,
		dtos.NotificationURLRequest{URL: ntfyURL, Kinds: patch.Set([]string{events.KindGrabbed, events.KindImportFailed, events.KindGrabbed})}, http.StatusCreated)
	if !slices.Equal(added.Kinds, []string{events.KindImportFailed, events.KindGrabbed}) || added.Label != "Ntfy" {
		t.Fatalf("added = %+v, want deduped kinds in catalogue order and the service as label", added)
	}

	label := "Desk"
	renamed := call[dtos.NotificationURLResponse](t, me, http.MethodPatch, urlsPath+"/"+added.ID, dtos.NotificationURLChangeRequest{Label: &label}, http.StatusOK)
	if renamed.Label != label || !slices.Equal(renamed.Kinds, added.Kinds) {
		t.Errorf("renamed = %+v, want the new label and the same kinds", renamed)
	}
	cleared := call[dtos.NotificationURLResponse](t, me, http.MethodPatch, urlsPath+"/"+added.ID, dtos.NotificationURLChangeRequest{Kinds: []string{}}, http.StatusOK)
	if len(cleared.Kinds) != 0 || cleared.Label != label {
		t.Errorf("cleared = %+v, want no kinds", cleared)
	}
}

func TestSendTestReportsTheOutcome(t *testing.T) {
	h := newHarness(t)
	user := h.requester("alice")
	me := h.serve(&user)
	added := call[dtos.NotificationURLResponse](t, me, http.MethodPost, urlsPath, dtos.NotificationURLRequest{URL: ntfyURL}, http.StatusCreated)
	path := urlsPath + "/" + added.ID + "/test"

	call[any](t, me, http.MethodPost, path, nil, http.StatusNoContent)
	if sent := h.sender.messages(); len(sent) != 1 || sent[0] != services.TestMessage {
		t.Errorf("sent = %+v, want the test message", sent)
	}

	h.sender.failNext(clients.ErrRejected)
	call[any](t, me, http.MethodPost, path, nil, http.StatusUnprocessableEntity)
	h.sender.failNext(clients.ErrNotificationUnavailable)
	call[any](t, me, http.MethodPost, path, nil, http.StatusServiceUnavailable)
	if urls := get[[]dtos.NotificationURLResponse](t, me, urlsPath, http.StatusOK); urls[0].LastError == "" {
		t.Errorf("url = %+v, want the failure stored", urls[0])
	}
}

func TestNotificationKindsFollowTheRole(t *testing.T) {
	h := newHarness(t)
	admin, user := h.admin("admin"), h.requester("alice")

	requesterKinds := get[[]dtos.NotificationKindResponse](t, h.serve(&user), "/api/activity/notification-kinds", http.StatusOK)
	for _, kind := range requesterKinds {
		if kind.Scope != domain.ScopeRequester || kind.OptIn {
			t.Errorf("requester may subscribe to %+v", kind)
		}
	}
	adminKinds := get[[]dtos.NotificationKindResponse](t, h.serve(&admin), "/api/activity/notification-kinds", http.StatusOK)
	if len(adminKinds) != len(services.KindSpecs) || len(requesterKinds) == 0 || len(requesterKinds) >= len(adminKinds) {
		t.Errorf("admin kinds %d, requester kinds %d", len(adminKinds), len(requesterKinds))
	}
}

func TestNotificationsEndpoints(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.requester("alice"), h.requester("bob")
	h.deliver(h.approvedRequest(alice, h.movie()))
	h.app.Advance(time.Minute)
	h.deliver(h.approvedRequest(alice, h.movie()))
	me := h.serve(&alice)

	list := get[dtos.NotificationListResponse](t, me, "/api/activity/notifications", http.StatusOK)
	if len(list.Notifications) != 2 || list.UnreadCount != 2 || !list.Notifications[0].CreatedAt.After(list.Notifications[1].CreatedAt) {
		t.Fatalf("list = %+v, want 2 unread, newest first", list)
	}
	first := list.Notifications[0].ID
	call[any](t, h.serve(&bob), http.MethodPost, "/api/activity/notifications/"+first+"/read", nil, http.StatusNotFound)
	call[any](t, me, http.MethodPost, "/api/activity/notifications/"+first+"/read", nil, http.StatusNoContent)

	unread := get[dtos.NotificationListResponse](t, me, "/api/activity/notifications?unread=true", http.StatusOK)
	if len(unread.Notifications) != 1 || unread.UnreadCount != 1 {
		t.Errorf("unread = %+v, want 1", unread)
	}
	call[any](t, me, http.MethodPost, "/api/activity/notifications/read-all", nil, http.StatusNoContent)
	if after := get[dtos.NotificationListResponse](t, me, "/api/activity/notifications", http.StatusOK); after.UnreadCount != 0 {
		t.Errorf("unread count = %d after read-all", after.UnreadCount)
	}
	get[any](t, h.serve(nil), "/api/activity/notifications", http.StatusUnauthorized)
}
