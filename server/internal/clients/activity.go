package clients

import (
	"context"

	"github.com/bwees/gusset/apperr"
)

// NotificationSender is implemented by internal/clients/shoutrrr (the nicholas-fedor fork).
type NotificationSender interface {
	// Validate parses a shoutrrr URL (discord://, telegram://, ntfy://, pushover://, smtp://, …).
	// ErrInvalidURL for unknown schemes or malformed tokens. No network call.
	Validate(url string) error
	// Send delivers one message. Returns ErrRejected (4xx from the service) or ErrUnavailable (network/5xx).
	Send(ctx context.Context, url string, m NotificationMessage) error
}

type NotificationMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"`
}

// A client sees these errors when it adds or tests a URL.
var (
	ErrInvalidURL = apperr.New(apperr.KindInvalid, "invalid_notification_url",
		"That isn't a notification URL Magpie can use. Check the scheme and token.")
	ErrRejected                = apperr.New(apperr.KindInvalid, "notification_rejected", "The service refused the message")
	ErrNotificationUnavailable = apperr.New(apperr.KindUnavailable, "notification_unavailable", "The service couldn't be reached")
)
