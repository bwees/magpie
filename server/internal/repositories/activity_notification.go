package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
)

func (r *ActivityRepository) AddNotification(ctx context.Context, row *models.NotificationRow) error {
	return r.db.Conn(ctx).Create(row).Error
}

// MarkRead marks one of the user's notifications read. ErrNotificationNotFound if it isn't theirs.
func (r *ActivityRepository) MarkRead(ctx context.Context, user domain.UserID, id string, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		var count int64
		if err := r.db.Conn(ctx).Model(&models.NotificationRow{}).Where("id = ? AND user_id = ?", id, user).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return domain.ErrNotificationNotFound
		}
		return r.db.Conn(ctx).Model(&models.NotificationRow{}).Where("id = ? AND read_at IS NULL", id).Update("read_at", at.UTC()).Error
	})
}

func (r *ActivityRepository) MarkAllRead(ctx context.Context, user domain.UserID, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Model(&models.NotificationRow{}).Where("user_id = ? AND read_at IS NULL", user).Update("read_at", at.UTC()).Error
	})
}

// PruneNotifications deletes in-app notifications created before cutoff.
func (r *ActivityRepository) PruneNotifications(ctx context.Context, cutoff time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Where("created_at < ?", cutoff.UTC()).Delete(&models.NotificationRow{}).Error
	})
}

func (r *ActivityRepository) NotificationURLs(ctx context.Context, user domain.UserID) ([]models.NotificationURLRow, error) {
	var rows []models.NotificationURLRow
	return rows, r.db.Conn(ctx).Where("user_id = ?", user).Order("created_at, id").Find(&rows).Error
}

// NotificationURL returns a URL by ID. ErrURLNotFound if there is none.
func (r *ActivityRepository) NotificationURL(ctx context.Context, id string) (models.NotificationURLRow, error) {
	var row models.NotificationURLRow
	err := r.db.Conn(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, domain.ErrURLNotFound
	}
	return row, err
}

// AddNotificationURL stores row unless the user already has limit URLs.
func (r *ActivityRepository) AddNotificationURL(ctx context.Context, row *models.NotificationURLRow, limit int) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		var count int64
		if err := r.db.Conn(ctx).Model(&models.NotificationURLRow{}).Where("user_id = ?", row.UserID).Count(&count).Error; err != nil {
			return err
		}
		if count >= int64(limit) {
			return domain.ErrTooManyURLs
		}
		return r.db.Conn(ctx).Create(row).Error
	})
}

func (r *ActivityRepository) SaveNotificationURL(ctx context.Context, row *models.NotificationURLRow) error {
	return r.db.Write(ctx, func(ctx context.Context) error { return r.db.Conn(ctx).Save(row).Error })
}

func (r *ActivityRepository) DeleteNotificationURL(ctx context.Context, id string) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Delete(&models.NotificationURLRow{ID: id}).Error
	})
}

// UrlsSubscribedTo returns every URL whose kinds include kind.
func (r *ActivityRepository) UrlsSubscribedTo(ctx context.Context, kind string) ([]models.NotificationURLRow, error) {
	var rows []models.NotificationURLRow
	err := r.db.Conn(ctx).Where("EXISTS (SELECT 1 FROM json_each(kinds) WHERE json_each.value = ?)", kind).Order("created_at, id").Find(&rows).Error
	return rows, err
}

// RecordSent clears the URL's last error after a delivery.
func (r *ActivityRepository) RecordSent(ctx context.Context, id string, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Model(&models.NotificationURLRow{}).Where("id = ?", id).
			Updates(map[string]any{"last_sent_at": at.UTC(), "last_error": ""}).Error
	})
}

func (r *ActivityRepository) RecordFailure(ctx context.Context, id string, reason string) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Model(&models.NotificationURLRow{}).Where("id = ?", id).Update("last_error", reason).Error
	})
}
