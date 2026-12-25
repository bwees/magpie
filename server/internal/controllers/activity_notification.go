package controllers

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
)

func (c *ActivityController) notifications(ctx context.Context, in dtos.ListNotificationsRequest) (dtos.NotificationListResponse, error) {
	notifications, unread, err := c.service.Notifications(ctx, in.User.User, in.Unread, domain.Page(in.PageQuery))
	return dtos.NotificationListResponse{Notifications: mapAll(notifications, notificationResponse), UnreadCount: unread}, err
}

func (c *ActivityController) markRead(ctx context.Context, in dtos.NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.MarkRead(ctx, in.User.User, in.ID)
}

func (c *ActivityController) markAllRead(ctx context.Context, in dtos.NotificationUser) (gusset.None, error) {
	return gusset.None{}, c.service.MarkAllRead(ctx, in.User.User)
}

func (c *ActivityController) notificationKinds(_ context.Context, in dtos.NotificationUser) ([]dtos.NotificationKindResponse, error) {
	return mapAll(services.KindsFor(in.User.Admin), func(k services.KindSpec) dtos.NotificationKindResponse {
		return dtos.NotificationKindResponse{Kind: k.Kind, Label: k.Label, Scope: k.Scope, OptIn: k.OptIn, Default: k.Default(in.User.Admin)}
	}), nil
}

func (c *ActivityController) notificationURLs(ctx context.Context, in dtos.NotificationUser) ([]dtos.NotificationURLResponse, error) {
	urls, err := c.service.NotificationURLs(ctx, in.User)
	return mapAll(urls, notificationURLResponse), err
}

func (c *ActivityController) addNotificationURL(ctx context.Context, in dtos.NotificationURLRequest) (dtos.NotificationURLResponse, error) {
	added := services.NewNotificationURL{Label: in.Label, URL: in.URL}
	if in.Kinds.Value != nil {
		added.Kinds = *in.Kinds.Value
	}
	row, err := c.service.AddNotificationURL(ctx, in.User, added)
	return notificationURLResponse(row), err
}

func (c *ActivityController) updateNotificationURL(ctx context.Context, in dtos.NotificationURLChangeRequest) (dtos.NotificationURLResponse, error) {
	updated, err := c.service.UpdateNotificationURL(ctx, in.User, in.ID, services.NotificationURLChange{Label: in.Label, Kinds: in.Kinds})
	return notificationURLResponse(updated), err
}

func (c *ActivityController) deleteNotificationURL(ctx context.Context, in dtos.NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.DeleteNotificationURL(ctx, in.User, in.ID)
}

func (c *ActivityController) testNotificationURL(ctx context.Context, in dtos.NotificationByID) (gusset.None, error) {
	return gusset.None{}, c.service.TestNotificationURL(ctx, in.User, in.ID)
}

func notificationResponse(n domain.Notification) dtos.NotificationResponse {
	return dtos.NotificationResponse(n)
}

func notificationURLResponse(u services.NotificationURL) dtos.NotificationURLResponse {
	return dtos.NotificationURLResponse{
		ID: u.ID, Label: u.Label, MaskedURL: u.Masked, Kinds: u.Kinds,
		CreatedAt: u.CreatedAt, LastSentAt: u.LastSentAt, LastError: u.LastError,
	}
}
