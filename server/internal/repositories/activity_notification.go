package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// unread notifications are not read, and their problem has not cleared.
var unread = ant.And(ant.IsNull(&models.Notifications.ReadAt), ant.IsNull(&models.Notifications.ResolvedAt))

func (r *ActivityRepository) Notifications(ctx context.Context, user domain.UserID, unreadOnly bool, p domain.Page) ([]domain.Notification, error) {
	q := database.Tables(ctx, r.db).Notifications.Where(ant.Eq(&models.Notifications.UserID, string(user)))
	if unreadOnly {
		q = q.Where(unread)
	}
	rows, err := all(paged(q, &models.Notifications.CreatedAt, &models.Notifications.ID, p).All(ctx))
	if err != nil {
		return nil, err
	}
	return Convert(rows, func(n models.NotificationRow) (domain.Notification, error) { return n.Notification(), nil })
}

func (r *ActivityRepository) UnreadCount(ctx context.Context, user domain.UserID) (int, error) {
	count, err := database.Tables(ctx, r.db).Notifications.Where(ant.Eq(&models.Notifications.UserID, string(user)), unread).Count(ctx)
	return int(count), err
}

func (r *ActivityRepository) AddNotification(ctx context.Context, row *models.NotificationRow) error {
	return database.Tables(ctx, r.db).Notifications.Insert(ctx, row)
}

// MarkRead marks one of the user's notifications read. ErrNotificationNotFound if it isn't theirs.
func (r *ActivityRepository) MarkRead(ctx context.Context, user domain.UserID, id string, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		notification := database.Tables(ctx, r.db).Notifications.Where(ant.Eq(&models.Notifications.ID, id), ant.Eq(&models.Notifications.UserID, string(user)))
		if found, err := notification.Exists(ctx); err != nil {
			return err
		} else if !found {
			return domain.ErrNotificationNotFound
		}
		return markRead(ctx, notification, at)
	})
}

func (r *ActivityRepository) MarkAllRead(ctx context.Context, user domain.UserID, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return markRead(ctx, database.Tables(ctx, r.db).Notifications.Where(ant.Eq(&models.Notifications.UserID, string(user))), at)
	})
}

func markRead(ctx context.Context, notifications *ant.Query[models.NotificationRow], at time.Time) error {
	at = at.UTC()
	return only(notifications.Where(ant.IsNull(&models.Notifications.ReadAt)).Update(ctx, ant.Set(&models.Notifications.ReadAt, &at)))
}

// PruneNotifications deletes in-app notifications created before cutoff.
func (r *ActivityRepository) PruneNotifications(ctx context.Context, cutoff time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).Notifications.Where(ant.Lt(&models.Notifications.CreatedAt, cutoff.UTC())).Delete(ctx))
	})
}

func (r *ActivityRepository) NotificationURLs(ctx context.Context, user domain.UserID) ([]models.NotificationURLRow, error) {
	return r.notificationURLs(ctx, ant.Eq(&models.NotificationURLs.UserID, string(user)))
}

// UrlsSubscribedTo returns every URL whose kinds include kind.
func (r *ActivityRepository) UrlsSubscribedTo(ctx context.Context, kind string) ([]models.NotificationURLRow, error) {
	return r.notificationURLs(ctx, ant.JSONContains(&models.NotificationURLs.Kinds, []string{kind}))
}

func (r *ActivityRepository) notificationURLs(ctx context.Context, which ant.Cond) ([]models.NotificationURLRow, error) {
	return all(database.Tables(ctx, r.db).NotificationURLs.Where(which).
		OrderBy(&models.NotificationURLs.CreatedAt).ThenBy(&models.NotificationURLs.ID).All(ctx))
}

// NotificationURL returns a URL by ID. ErrURLNotFound if there is none.
func (r *ActivityRepository) NotificationURL(ctx context.Context, id string) (models.NotificationURLRow, error) {
	row, err := one(database.Tables(ctx, r.db).NotificationURLs.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, domain.ErrURLNotFound
	}
	return row, err
}

// AddNotificationURL stores row unless the user already has limit URLs.
func (r *ActivityRepository) AddNotificationURL(ctx context.Context, row *models.NotificationURLRow, limit int) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		urls := &database.Tables(ctx, r.db).NotificationURLs
		if count, err := urls.Where(ant.Eq(&models.NotificationURLs.UserID, row.UserID)).Count(ctx); err != nil {
			return err
		} else if count >= int64(limit) {
			return domain.ErrTooManyURLs
		}
		return urls.Insert(ctx, row)
	})
}

func (r *ActivityRepository) SaveNotificationURL(ctx context.Context, row *models.NotificationURLRow) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).NotificationURLs.Upsert(ctx, row, ant.OnConflict(&models.NotificationURLs.ID)))
	})
}

func (r *ActivityRepository) DeleteNotificationURL(ctx context.Context, id string) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).NotificationURLs.Where(ant.Eq(&models.NotificationURLs.ID, id)).Delete(ctx))
	})
}

// RecordSent clears the URL's last error after a delivery.
func (r *ActivityRepository) RecordSent(ctx context.Context, id string, at time.Time) error {
	at = at.UTC()
	return r.updateNotificationURL(ctx, id, ant.Set(&models.NotificationURLs.LastSentAt, &at), ant.Set(&models.NotificationURLs.LastError, ""))
}

func (r *ActivityRepository) RecordFailure(ctx context.Context, id string, reason string) error {
	return r.updateNotificationURL(ctx, id, ant.Set(&models.NotificationURLs.LastError, reason))
}

func (r *ActivityRepository) updateNotificationURL(ctx context.Context, id string, changes ...ant.Assignment) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).NotificationURLs.Where(ant.Eq(&models.NotificationURLs.ID, id)).Update(ctx, changes...))
	})
}
