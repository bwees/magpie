package activity

import (
	"context"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset"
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
	Kind  string    `json:"kind"`
	Label string    `json:"label"`
	Scope KindScope `json:"scope"`
	OptIn bool      `json:"optIn"`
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

func (c *Controller) notifications(ctx context.Context, in ListNotificationsRequest) (NotificationListResponse, error) {
	notifications, unread, err := c.service.Notifications(ctx, in.User.User, in.Unread, api.Page(in.PageQuery))
	return NotificationListResponse{Notifications: mapAll(notifications, notificationResponse), UnreadCount: unread}, err
}

func (c *Controller) markRead(ctx context.Context, in NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.MarkRead(ctx, in.User.User, in.ID)
}

func (c *Controller) markAllRead(ctx context.Context, in NotificationUser) (gusset.None, error) {
	return gusset.None{}, c.service.MarkAllRead(ctx, in.User.User)
}

func (c *Controller) notificationKinds(_ context.Context, in NotificationUser) ([]NotificationKindResponse, error) {
	return mapAll(KindsFor(in.User.Admin), func(k KindSpec) NotificationKindResponse {
		return NotificationKindResponse{Kind: k.Kind, Label: k.Label, Scope: k.Scope, OptIn: k.OptIn, Default: k.Default(in.User.Admin)}
	}), nil
}

func (c *Controller) notificationURLs(ctx context.Context, in NotificationUser) ([]NotificationURLResponse, error) {
	urls, err := c.service.NotificationURLs(ctx, in.User)
	return mapAll(urls, notificationURLResponse), err
}

func (c *Controller) addNotificationURL(ctx context.Context, in NotificationURLRequest) (NotificationURLResponse, error) {
	added := NewNotificationURL{Label: in.Label, URL: in.URL}
	if in.Kinds.Value != nil {
		added.Kinds = *in.Kinds.Value
	}
	row, err := c.service.AddNotificationURL(ctx, in.User, added)
	return notificationURLResponse(row), err
}

func (c *Controller) updateNotificationURL(ctx context.Context, in NotificationURLChangeRequest) (NotificationURLResponse, error) {
	updated, err := c.service.UpdateNotificationURL(ctx, in.User, in.ID, NotificationURLChange{Label: in.Label, Kinds: in.Kinds})
	return notificationURLResponse(updated), err
}

func (c *Controller) deleteNotificationURL(ctx context.Context, in NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.DeleteNotificationURL(ctx, in.User, in.ID)
}

func (c *Controller) testNotificationURL(ctx context.Context, in NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.TestNotificationURL(ctx, in.User, in.ID)
}

func notificationResponse(n api.Notification) NotificationResponse {
	return NotificationResponse(n)
}

func notificationURLResponse(u NotificationURL) NotificationURLResponse {
	return NotificationURLResponse{
		ID: u.ID, Label: u.Label, MaskedURL: u.Masked, Kinds: u.Kinds,
		CreatedAt: u.CreatedAt, LastSentAt: u.LastSentAt, LastError: u.LastError,
	}
}
