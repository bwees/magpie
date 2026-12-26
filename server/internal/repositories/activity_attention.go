package repositories

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Attention returns open attention items, oldest first, with their snooze and mute state. Activity's
// service hides snoozed and muted items.
func (r *ActivityRepository) Attention(ctx context.Context) ([]domain.AttentionItem, error) {
	var rows []models.AttentionRow
	if err := r.db.Conn(ctx).Where("cleared_at IS NULL").Order("opened_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return r.items(r.db.Conn(ctx), rows)
}

func (r *ActivityRepository) ResolvedAttention(ctx context.Context, since time.Time) ([]domain.AttentionItem, error) {
	var rows []models.AttentionRow
	err := r.db.Conn(ctx).Where("cleared_event_id IS NOT NULL AND dismissed_at IS NULL AND cleared_at >= ?", since.UTC()).
		Order("cleared_at DESC, id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return r.items(r.db.Conn(ctx), rows)
}

func (r *ActivityRepository) items(q *gorm.DB, rows []models.AttentionRow) ([]domain.AttentionItem, error) {
	var muted []string
	if err := q.Model(&models.AttentionMuteRow{}).Pluck("title_id", &muted).Error; err != nil {
		return nil, err
	}
	items := make([]domain.AttentionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Item(row.TitleID != nil && slices.Contains(muted, *row.TitleID)))
	}
	return items, nil
}

func (r *ActivityRepository) TitleFailures(ctx context.Context, title domain.TitleID) ([]models.PipelineRow, error) {
	var rows []models.PipelineRow
	err := r.db.Conn(ctx).Where("title_id = ? AND failed = ?", title, true).Order("season, number, episode_id").Find(&rows).Error
	return rows, err
}

func (r *ActivityRepository) OpenAttention(ctx context.Context, kind, ref string) (*models.AttentionRow, error) {
	var rows []models.AttentionRow
	err := r.db.Conn(ctx).Where("kind = ? AND ref = ? AND cleared_at IS NULL", kind, ref).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *ActivityRepository) AttentionItem(ctx context.Context, id string) (models.AttentionRow, error) {
	var row models.AttentionRow
	err := r.db.Conn(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, domain.ErrAttentionNotFound
	}
	return row, err
}

func (r *ActivityRepository) AddAttention(ctx context.Context, row *models.AttentionRow) error {
	return r.db.Conn(ctx).Create(row).Error
}

func (r *ActivityRepository) SaveAttention(ctx context.Context, row *models.AttentionRow) error {
	return r.db.Conn(ctx).Save(row).Error
}

// ClearDismissed records that the problem of the dismissed items cleared, so Undo does not show them
// again. It returns how many items it changed.
func (r *ActivityRepository) ClearDismissed(ctx context.Context, kind, ref string, at time.Time) (int64, error) {
	result := r.db.Conn(ctx).Model(&models.AttentionRow{}).
		Where("kind = ? AND ref = ? AND dismissed_at IS NOT NULL AND problem_cleared_at IS NULL", kind, ref).
		Update("problem_cleared_at", at.UTC())
	return result.RowsAffected, result.Error
}

func (r *ActivityRepository) OpenAttentionCount(ctx context.Context) (int, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&models.AttentionRow{}).Where("cleared_at IS NULL").Count(&count).Error
	return int(count), err
}

func (r *ActivityRepository) Mute(ctx context.Context, title string, at time.Time) error {
	return r.db.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&models.AttentionMuteRow{TitleID: title, MutedAt: at.UTC()}).Error
}

func (r *ActivityRepository) Unmute(ctx context.Context, title string) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.AttentionMuteRow{}).Error
}

// ResolveNotifications marks the notifications about (kind, ref) resolved.
func (r *ActivityRepository) ResolveNotifications(ctx context.Context, kind, ref string, at time.Time) error {
	return r.db.Conn(ctx).Model(&models.NotificationRow{}).
		Where("attention_kind = ? AND attention_ref = ? AND resolved_at IS NULL", kind, ref).
		Update("resolved_at", at.UTC()).Error
}
