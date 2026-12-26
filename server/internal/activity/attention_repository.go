package activity

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type attentionRow struct {
	ID             string `gorm:"primaryKey"`
	Kind           string
	Ref            string
	TitleID        *string `gorm:"column:title_id"`
	Text           string
	Action         string
	Cause          string
	Scope          string
	Subject        string
	JobID          *string `gorm:"column:job_id"`
	OpenedAt       time.Time
	OpenedEventID  string `gorm:"column:opened_event_id"`
	ClearedAt      *time.Time
	ClearedEventID *string `gorm:"column:cleared_event_id"`
	SnoozedUntil   *time.Time
	DismissedAt    *time.Time
	// ProblemClearedAt and ProblemClearedEventID tell when and by which event the problem of a dismissed item cleared.
	ProblemClearedAt      *time.Time
	ProblemClearedEventID *string `gorm:"column:problem_cleared_event_id"`
}

func (attentionRow) TableName() string { return "activity_attention" }

type attentionMuteRow struct {
	TitleID string `gorm:"column:title_id;primaryKey"`
	MutedAt time.Time
}

func (attentionMuteRow) TableName() string { return "activity_attention_mutes" }

func (r attentionRow) item(muted bool) api.AttentionItem {
	item := api.AttentionItem{
		ID: r.ID, Kind: r.Kind, Ref: r.Ref, Text: r.Text, Action: r.Action, OpenedAt: r.OpenedAt, Cause: r.Cause,
		Scope: r.Scope, Subject: r.Subject, SnoozedUntil: r.SnoozedUntil, Muted: muted, ClearedAt: r.ClearedAt,
	}
	if r.TitleID != nil {
		title := domain.TitleID(*r.TitleID)
		item.Title = &title
	}
	if r.JobID != nil {
		job := domain.JobID(*r.JobID)
		item.Job = &job
	}
	return item
}

// Attention returns open attention items, oldest first, with their snooze and mute state. Activity's
// service hides snoozed and muted items.
func (r *Repository) Attention(ctx context.Context) ([]api.AttentionItem, error) {
	var rows []attentionRow
	if err := r.db.Conn(ctx).Where("cleared_at IS NULL").Order("opened_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return r.items(r.db.Conn(ctx), rows)
}

func (r *Repository) resolvedAttention(ctx context.Context, since time.Time) ([]api.AttentionItem, error) {
	var rows []attentionRow
	err := r.db.Conn(ctx).Where("cleared_event_id IS NOT NULL AND dismissed_at IS NULL AND cleared_at >= ?", since.UTC()).
		Order("cleared_at DESC, id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return r.items(r.db.Conn(ctx), rows)
}

func (r *Repository) items(q *gorm.DB, rows []attentionRow) ([]api.AttentionItem, error) {
	var muted []string
	if err := q.Model(&attentionMuteRow{}).Pluck("title_id", &muted).Error; err != nil {
		return nil, err
	}
	items := make([]api.AttentionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item(row.TitleID != nil && slices.Contains(muted, *row.TitleID)))
	}
	return items, nil
}

func (r *Repository) titleFailures(ctx context.Context, title domain.TitleID) ([]pipelineRow, error) {
	var rows []pipelineRow
	err := r.db.Conn(ctx).Where("title_id = ? AND failed = ?", title, true).Order("season, number, episode_id").Find(&rows).Error
	return rows, err
}

func (r *Repository) openAttention(ctx context.Context, kind, ref string) (*attentionRow, error) {
	var rows []attentionRow
	err := r.db.Conn(ctx).Where("kind = ? AND ref = ? AND cleared_at IS NULL", kind, ref).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repository) attentionItem(ctx context.Context, id string) (attentionRow, error) {
	var row attentionRow
	err := r.db.Conn(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, ErrAttentionNotFound
	}
	return row, err
}

func (r *Repository) attentionSeen(ctx context.Context, kind, eventID string) (bool, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&attentionRow{}).
		Where("kind = ? AND (opened_event_id = ? OR cleared_event_id = ?)", kind, eventID, eventID).
		Count(&count).Error
	return count > 0, err
}

func (r *Repository) addAttention(ctx context.Context, row *attentionRow) error {
	return r.db.Conn(ctx).Create(row).Error
}

func (r *Repository) saveAttention(ctx context.Context, row *attentionRow) error {
	return r.db.Conn(ctx).Save(row).Error
}

func (r *Repository) clearAttention(ctx context.Context, row *attentionRow, eventID string, at time.Time) error {
	at = at.UTC()
	row.ClearedAt, row.ClearedEventID = &at, &eventID
	return r.db.Conn(ctx).Save(row).Error
}

// clearDismissed records that the problem of the dismissed items cleared, so Undo does not show them
// again. It returns how many items it changed.
func (r *Repository) clearDismissed(ctx context.Context, kind, ref, eventID string, at time.Time) (int64, error) {
	result := r.db.Conn(ctx).Model(&attentionRow{}).
		Where("kind = ? AND ref = ? AND dismissed_at IS NOT NULL AND problem_cleared_at IS NULL AND opened_event_id < ?", kind, ref, eventID).
		Updates(map[string]any{"problem_cleared_at": at.UTC(), "problem_cleared_event_id": eventID})
	return result.RowsAffected, result.Error
}

func (r *Repository) openAttentionCount(ctx context.Context) (int, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&attentionRow{}).Where("cleared_at IS NULL").Count(&count).Error
	return int(count), err
}

func (r *Repository) mute(ctx context.Context, title string, at time.Time) error {
	return r.db.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&attentionMuteRow{TitleID: title, MutedAt: at.UTC()}).Error
}

func (r *Repository) unmute(ctx context.Context, title string) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&attentionMuteRow{}).Error
}

// resolveNotifications marks the notifications about (kind, ref) that came before the clearing event resolved.
func (r *Repository) resolveNotifications(ctx context.Context, kind, ref, eventID string, at time.Time) error {
	return r.db.Conn(ctx).Model(&notificationRow{}).
		Where("attention_kind = ? AND attention_ref = ? AND resolved_at IS NULL AND event_id < ?", kind, ref, eventID).
		Update("resolved_at", at.UTC()).Error
}

// clearedAfter returns when an item of (kind, ref) that was open at eventID cleared, or nil. A handler can
// write a notification after the attention handler already cleared its item.
func (r *Repository) clearedAfter(ctx context.Context, kind, ref, eventID string) (*time.Time, error) {
	var rows []attentionRow
	err := r.db.Conn(ctx).Where("kind = ? AND ref = ? AND opened_event_id <= ? AND (cleared_event_id > ? OR problem_cleared_event_id > ?)",
		kind, ref, eventID, eventID, eventID).
		Order("opened_event_id DESC").Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if row := rows[0]; row.ProblemClearedEventID != nil && *row.ProblemClearedEventID > eventID {
		return row.ProblemClearedAt, nil
	}
	return rows[0].ClearedAt, nil
}
