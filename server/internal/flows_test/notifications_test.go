package flows_test

import (
	"net/http"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity"
	activityapi "magpie/internal/activity/api"
	activityfakes "magpie/internal/activity/fakes"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"

	"github.com/bwees/gusset/patch"
)

const (
	notificationsPath    = "/api/activity/notifications"
	notificationURLsPath = "/api/activity/notification-urls"
	flowNtfyURL          = "ntfy://ntfy.sh/magpie-flow"
)

// An admin subscribed to import failures hears about one in-app and on their URL, through the send job.
func TestImportFailureReachesTheBellAndTheAdminsURL(t *testing.T) {
	sender := activityfakes.NewNotificationSender()
	h := boot(t, sender)
	h.signInAsAdmin()
	h.send[activity.NotificationURLResponse](h.admin, http.StatusCreated, http.MethodPost, notificationURLsPath,
		activity.NotificationURLRequest{URL: flowNtfyURL, Kinds: patch.Set([]string{activityapi.KindImportFailed})})

	download := domain.NewID[domain.DownloadID]()
	h.Deliver(t, acquisitionapi.ReleaseGrabbed{Download: download, Title: domain.NewID[domain.TitleID]()})
	h.Deliver(t, libraryapi.ImportFailed{Download: download, Reason: "no video file"})

	list := h.admin.Get[activity.NotificationListResponse](notificationsPath, nil)
	if list.UnreadCount != 1 || list.Notifications[0].Kind != activityapi.KindImportFailed {
		t.Errorf("notifications = %+v, want one unread IMPORT_FAILED", list)
	}
	if sent := sender.Sent(); len(sent) != 1 || sent[0].URL != flowNtfyURL {
		t.Errorf("sent = %+v, want one to the admin's URL", sent)
	}
}
