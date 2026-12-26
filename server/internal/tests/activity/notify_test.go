package activity_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset"
)

const (
	ntfyURL      = "ntfy://ntfy.sh/secret-topic-token"
	importReason = "no video file in the download"
)

func kindsOf(notifications []domain.Notification) []string {
	kinds := make([]string, 0, len(notifications))
	for _, n := range notifications {
		kinds = append(kinds, n.Kind)
	}
	return kinds
}

// Seed 10.
func TestRequestApprovedNotifiesOnlyTheRequester(t *testing.T) {
	h := newHarness(t)
	admin, user := h.admin("admin"), h.requester("alice")
	title := h.movie()

	h.deliver(h.approvedRequest(user, title))

	got := h.notifications(user)
	if len(got) != 1 || got[0].Kind != events.KindRequestApproved || got[0].Title != movieName+" was approved" {
		t.Fatalf("requester notifications = %+v, want one REQUEST_APPROVED for %s", got, movieName)
	}
	if got[0].Link != services.TitleLink(title) || got[0].Read {
		t.Errorf("notification = %+v, want an unread link to the title", got[0])
	}
	created := h.app.Events[events.NotificationCreated]()
	if len(created) != 1 || created[0].User != user.User || created[0].Notification != got[0].ID {
		t.Errorf("NotificationCreated = %+v, want one for the requester", created)
	}
	if n := h.notifications(admin); len(n) != 0 {
		t.Errorf("admin got %+v, want nothing", n)
	}
}

// importFailed walks a download to a failed import for title.
func importFailed(h *harness, title domain.TitleID) {
	download := domain.NewID[domain.DownloadID]()
	h.deliver(events.ReleaseGrabbed{Download: download, Title: title, Release: releaseName})
	h.deliver(events.ImportFailed{Download: download, Reason: importReason})
}

// Seed 11.
func TestImportFailedNotifiesEnabledAdminsAndTheirSubscribedURLs(t *testing.T) {
	h := newHarness(t)
	first, second, user := h.admin("first"), h.admin("second"), h.requester("alice")
	disabled := h.admin("disabled")
	h.users.Put(domain.User{ID: disabled.User, Username: "disabled", Role: domain.RoleAdmin, Disabled: true})
	subscribed := h.subscribe(first, events.KindImportFailed)
	h.subscribe(second, events.KindDownloadFailed)
	title := h.movie()
	h.sends()

	importFailed(h, title)

	for _, admin := range []domain.Principal{first, second} {
		got := h.notifications(admin)
		if !slices.Equal(kindsOf(got), []string{events.KindImportFailed}) || got[0].Body != importReason {
			t.Errorf("admin notifications = %+v, want one IMPORT_FAILED with the reason", got)
		}
	}
	for _, nobody := range []domain.Principal{disabled, user} {
		if got := h.notifications(nobody); len(got) != 0 {
			t.Errorf("%s got %+v, want nothing", nobody.User, got)
		}
	}
	sends := h.sends()
	if len(sends) != 1 || sends[0].URL != subscribed.ID || sends[0].Kind != events.KindImportFailed {
		t.Fatalf("sends = %+v, want one to the subscribed URL", sends)
	}
	if sends[0].Message.Title != "Import failed: "+movieName {
		t.Errorf("message = %+v", sends[0].Message)
	}
}

func TestAnAdminWhoSeesOnlyTheirTitlesGetsNoticesOnlyForThem(t *testing.T) {
	h := newHarness(t)
	owner, other := h.admin("owner"), h.admin("other")
	h.users.Put(domain.User{ID: other.User, Username: "other", Role: domain.RoleAdmin, OnlyOwnTitles: true})
	h.subscribe(other, events.KindImportFailed)
	title := h.movie()
	h.requests.PutOwners(title, []domain.UserID{owner.User})
	h.sends()

	importFailed(h, title)
	h.deliver(events.RequestCreated{Request: domain.NewID[domain.RequestID](), User: owner.User, Kind: domain.MediaKindMovie})

	if got := kindsOf(h.notifications(owner)); !slices.Equal(got, []string{events.KindRequestPending, events.KindImportFailed}) {
		t.Errorf("the owner's notifications = %v, want the request and the failure", got)
	}
	if got := kindsOf(h.notifications(other)); !slices.Equal(got, []string{events.KindRequestPending}) {
		t.Errorf("the other admin's notifications = %v, want only the request", got)
	}
	if sends := h.sends(); len(sends) != 0 {
		t.Errorf("sends = %+v, want none to the other admin's URL", sends)
	}

	h.requests.PutOwners(title, []domain.UserID{owner.User, other.User})
	importFailed(h, title)
	if sends := h.sends(); len(sends) != 1 {
		t.Errorf("sends = %+v, want one once the title is in the other admin's library", sends)
	}
}

// Seed 13.
func TestOptInKindsNeverGoInApp(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	title := h.movie()

	h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Release: releaseName})
	if got, sends := h.notifications(admin), h.sends(); len(got) != 0 || len(sends) != 0 {
		t.Fatalf("without a subscriber: notifications %+v, sends %+v; want none", got, sends)
	}

	h.subscribe(admin, events.KindGrabbed)
	h.deliver(events.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Release: releaseName})
	if got := h.notifications(admin); len(got) != 0 {
		t.Errorf("notifications = %+v, want none in-app for an opt-in kind", got)
	}
	if sends := h.sends(); len(sends) != 1 || sends[0].Kind != events.KindGrabbed {
		t.Errorf("sends = %+v, want one GRABBED", sends)
	}
}

func TestBlockedFileRejectionIsOptIn(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	h.subscribe(admin, events.KindBlockedFileRejected)
	title := h.movie()
	blocked := "Dune/setup.exe"

	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectionReason("STALLED")})
	h.deliver(events.ReleaseRejected{Title: title, Release: releaseName, Reason: domain.RejectionReason("BLOCKED_FILE"), BlockedFile: &blocked})

	if sends := h.sends(); len(sends) != 1 || !strings.Contains(sends[0].Message.Body, blocked) {
		t.Errorf("sends = %+v, want one naming the blocked file", sends)
	}
}

// Seed 20.
func TestOnlyFinalTranscodeFailuresNotify(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	title := h.movie()
	file := availableMovie(h, title)

	h.deliver(events.JobFailed{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFile: file, Reason: "encoder crashed"})
	if got := h.notifications(admin); len(got) != 0 {
		t.Fatalf("non-final failure notified: %+v", got)
	}
	if items := h.attention(); len(items) != 0 {
		t.Fatalf("non-final failure opened %+v", items)
	}

	h.deliver(events.JobFailed{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFile: file, Reason: "encoder crashed", Final: true})
	got := h.notifications(admin)
	if !slices.Equal(kindsOf(got), []string{events.KindTranscodeFailed}) || got[0].Title != "Transcode failed: "+movieName {
		t.Errorf("notifications = %+v, want one TRANSCODE_FAILED naming the title", got)
	}
	if items := h.attention(); len(items) != 1 || items[0].Kind != domain.AttentionTranscodeFailed {
		t.Errorf("attention = %+v, want one TRANSCODE_FAILED item", items)
	}
}

func TestRequesterURLsGetOnlyTheirOwnNotices(t *testing.T) {
	h := newHarness(t)
	admin, alice, bob := h.admin("admin"), h.requester("alice"), h.requester("bob")
	aliceURL := h.subscribe(alice, events.KindRequestApproved)
	h.subscribe(bob, events.KindRequestApproved)
	adminURL := h.subscribe(admin, events.KindRequestApproved)

	h.deliver(h.approvedRequest(alice, h.movie()))

	var urls []string
	for _, send := range h.sends() {
		urls = append(urls, send.URL)
	}
	slices.Sort(urls)
	want := []string{aliceURL.ID, adminURL.ID}
	slices.Sort(want)
	if !slices.Equal(urls, want) {
		t.Errorf("sends went to %v, want alice's URL and the admin's", urls)
	}
}

func TestIssueRepliesByTheReporterGoToAdmins(t *testing.T) {
	h := newHarness(t)
	admin, reporter := h.admin("admin"), h.requester("alice")
	issue := domain.NewID[domain.IssueID]()
	h.requests.PutIssue(domain.Issue{ID: issue, User: reporter.User, Title: h.movie(), Kind: domain.IssueKindOther, Status: domain.IssueStatusOpen})

	h.deliver(events.IssueCommented{Issue: issue, Author: reporter.User, Reporter: reporter.User})
	if got := h.notifications(admin); !slices.Equal(kindsOf(got), []string{events.KindIssueReply}) {
		t.Errorf("admin notifications = %+v, want the reporter's reply", got)
	}
	if got := h.notifications(reporter); len(got) != 0 {
		t.Errorf("reporter was told about their own reply: %+v", got)
	}

	h.deliver(events.IssueCommented{Issue: issue, Author: admin.User, Reporter: reporter.User})
	got := h.notifications(reporter)
	if !slices.Equal(kindsOf(got), []string{events.KindIssueReply}) {
		t.Fatalf("reporter notifications = %+v, want the admin's reply", got)
	}
	if want := "/requests?issue=" + string(issue); got[0].Link != want {
		t.Errorf("link = %q, want the issue's thread %q", got[0].Link, want)
	}
}

// Seed 14.
func TestUnavailableServiceIsRetriedThenItsErrorIsStored(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	subscribed := h.subscribe(admin, events.KindImportFailed)
	h.sender.failNext(slices.Repeat([]error{clients.ErrNotificationUnavailable}, services.SendAttempts)...)

	err := h.db.Write(t.Context(), func(ctx context.Context) error {
		return h.app.Get[*gusset.Events]().Publish(ctx, events.ImportFailed{Download: domain.NewID[domain.DownloadID](), Reason: importReason})
	})
	if err != nil {
		t.Fatal(err)
	}
	if gaveUp := h.app.GaveUp(); len(gaveUp) != 1 {
		t.Errorf("gave up %+v, want the send", gaveUp)
	}

	if sent := h.sender.messages(); len(sent) != 0 {
		t.Errorf("sent %+v after each attempt failed, want nothing", sent)
	}
	got := h.url(admin, subscribed.ID)
	if !strings.Contains(got.LastError, clients.ErrNotificationUnavailable.Error()) || got.LastSentAt != nil {
		t.Errorf("url = %+v, want the last error stored", got)
	}
	if n := h.notifications(admin); len(n) != 1 {
		t.Errorf("in-app notifications = %+v, want it kept", n)
	}
}

func TestDeliveryClearsTheLastError(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	subscribed := h.subscribe(admin, events.KindImportFailed)
	h.sender.failNext(clients.ErrRejected)
	importFailed(h, h.movie())
	if got := h.url(admin, subscribed.ID); !strings.Contains(got.LastError, clients.ErrRejected.Error()) {
		t.Fatalf("url = %+v, want a refused message stored at once", got)
	}

	importFailed(h, h.movie())

	got := h.url(admin, subscribed.ID)
	if got.LastError != "" || got.LastSentAt == nil || len(h.sender.messages()) != 1 {
		t.Errorf("url = %+v, want the error cleared after a delivery", got)
	}
}

func TestSendsToADemotedAdminAreSkipped(t *testing.T) {
	h := newHarness(t)
	admin := h.admin("admin")
	subscribed := h.subscribe(admin, events.KindImportFailed)
	h.users.Put(domain.User{ID: admin.User, Username: "admin", Role: domain.RoleRequester})

	h.app.Enqueue(services.SendNotification{URL: subscribed.ID, Kind: events.KindImportFailed, Message: services.TestMessage})

	if sent := h.sender.messages(); len(sent) != 0 {
		t.Errorf("sent %+v to a requester, want an admin-only kind skipped", sent)
	}
}

func TestNotificationURLRules(t *testing.T) {
	h := newHarness(t)
	admin, user := h.admin("admin"), h.requester("alice")

	if _, err := h.service.AddNotificationURL(context.Background(), user, services.NewNotificationURL{URL: ntfyURL, Kinds: []string{events.KindImportFailed}}); !errors.Is(err, domain.ErrKindNotAllowed) {
		t.Errorf("requester subscribing to IMPORT_FAILED: err = %v", err)
	}
	if _, err := h.service.AddNotificationURL(context.Background(), user, services.NewNotificationURL{URL: "gopher://nowhere"}); !errors.Is(err, clients.ErrInvalidURL) {
		t.Errorf("invalid URL: err = %v", err)
	}
	for range domain.MaxNotificationURLs {
		h.subscribe(admin)
	}
	if _, err := h.service.AddNotificationURL(context.Background(), admin, services.NewNotificationURL{URL: ntfyURL}); !errors.Is(err, domain.ErrTooManyURLs) {
		t.Errorf("URL past the limit: err = %v", err)
	}
}

func TestNotificationsOlderThanTheRetentionArePruned(t *testing.T) {
	h := newHarness(t)
	user := h.requester("alice")
	h.deliver(h.approvedRequest(user, h.movie()))
	h.app.Advance((staleDays - freshDays) * services.Day)
	freshAt := h.app.Now()
	h.deliver(h.approvedRequest(user, h.movie()))

	h.app.Advance(freshDays * services.Day) // the prune runs each day

	if got := h.notifications(user); len(got) != 1 || !got[0].CreatedAt.Equal(freshAt) {
		t.Errorf("notifications = %+v, want only the fresh one", got)
	}
}

func TestMarkRead(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.requester("alice"), h.requester("bob")
	h.deliver(h.approvedRequest(alice, h.movie()))
	h.deliver(h.approvedRequest(alice, h.movie()))
	first := h.notifications(alice)[0]

	if err := h.service.MarkRead(context.Background(), bob.User, first.ID); !errors.Is(err, domain.ErrNotificationNotFound) {
		t.Errorf("marking someone else's notification: err = %v", err)
	}
	if err := h.service.MarkRead(context.Background(), alice.User, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, unread, _ := h.service.Notifications(context.Background(), alice.User, false, domain.Page{}); unread != 1 {
		t.Errorf("unread = %d, want 1", unread)
	}
	if err := h.service.MarkAllRead(context.Background(), alice.User); err != nil {
		t.Fatal(err)
	}
	if _, unread, _ := h.service.Notifications(context.Background(), alice.User, false, domain.Page{}); unread != 0 {
		t.Errorf("unread = %d after read-all, want 0", unread)
	}
}
