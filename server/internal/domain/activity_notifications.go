package domain

import (
	"fmt"

	"github.com/bwees/gusset/apperr"
)

// MaxNotificationURLs is how many URLs one user may add.
const MaxNotificationURLs = 10

var (
	ErrNotificationNotFound = apperr.New(apperr.KindNotFound, "notification_not_found", "no such notification")
	ErrURLNotFound          = apperr.New(apperr.KindNotFound, "notification_url_not_found", "no such notification URL")
	ErrTooManyURLs          = apperr.New(apperr.KindInvalid, "notification_url_limit",
		fmt.Sprintf("You can add at most %d notification URLs.", MaxNotificationURLs))
	ErrKindNotAllowed = apperr.New(apperr.KindInvalid, "notification_kind_not_allowed", "One of the events isn't available to your account.")
)
