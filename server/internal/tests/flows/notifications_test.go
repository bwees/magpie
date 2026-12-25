package flows_test

import (
	"net/http"
	"testing"

	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"

	"github.com/bwees/gusset/patch"
)

const (
	notificationsPath    = "/api/activity/notifications"
	notificationURLsPath = "/api/activity/notification-urls"
	flowNtfyURL          = "ntfy://ntfy.sh/magpie-flow"
)

// An admin subscribed to import failures hears about one in-app and on their URL, through the send job.
func TestImportFailureReachesTheBellAndTheAdminsURL(t *testing.T) {
	sender := fakes.NewNotificationSender()
	h := boot(t, sender)
	h.signInAsAdmin()
	h.send[dtos.NotificationURLResponse](h.admin, http.StatusCreated, http.MethodPost, notificationURLsPath,
		dtos.NotificationURLRequest{URL: flowNtfyURL, Kinds: patch.Set([]string{events.KindImportFailed})})

	download := domain.NewID[domain.DownloadID]()
	h.Deliver(t, events.ReleaseGrabbed{Download: download, Title: domain.NewID[domain.TitleID]()})
	h.Deliver(t, events.ImportFailed{Download: download, Reason: "no video file"})

	list := h.admin.Get[dtos.NotificationListResponse](notificationsPath, nil)
	if list.UnreadCount != 1 || list.Notifications[0].Kind != events.KindImportFailed {
		t.Errorf("notifications = %+v, want one unread IMPORT_FAILED", list)
	}
	if sent := sender.Sent(); len(sent) != 1 || sent[0].URL != flowNtfyURL {
		t.Errorf("sent = %+v, want one to the admin's URL", sent)
	}
}
