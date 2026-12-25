package dtos

import (
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/patch"
)

type NotificationResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
	// ResolvedAt is set once the problem the notification reported cleared; a resolved notification is not unread.
	ResolvedAt *time.Time `json:"resolvedAt"`
}

type NotificationListResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	UnreadCount   int                    `json:"unreadCount"`
}

type NotificationKindResponse struct {
	Kind  string           `json:"kind"`
	Label string           `json:"label"`
	Scope domain.KindScope `json:"scope"`
	OptIn bool             `json:"optIn"`
	// Default is true when a new URL starts subscribed to this kind.
	Default bool `json:"default"`
}

type NotificationURLResponse struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	MaskedURL  string     `json:"maskedUrl"`
	Kinds      []string   `json:"kinds"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastSentAt *time.Time `json:"lastSentAt"`
	LastError  string     `json:"lastError"`
}

type NotificationURLRequest struct {
	Label string `json:"label,omitzero"`
	URL   string `json:"url"`
	// Kinds left out or null starts the URL with the kinds marked default. An empty list subscribes to none.
	Kinds patch.Field[[]string] `json:"kinds,omitzero"`
	User  domain.Principal
}

// NotificationURLChangeRequest edits a URL's label or kinds. Fields left out stay as they are.
type NotificationURLChangeRequest struct {
	NotificationByID
	Label *string  `json:"label,omitzero"`
	Kinds []string `json:"kinds,omitzero"`
}

// NotificationByID is a notification or a notification URL of the user.
type NotificationByID struct {
	ID   string `path:"id"`
	User domain.Principal
}

type ListNotificationsRequest struct {
	Unread bool `query:"unread" doc:"Only unread notifications"`
	PageQuery
	User domain.Principal
}

type NotificationUser struct{ User domain.Principal }
