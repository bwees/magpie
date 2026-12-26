package repositories

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// Attention returns open attention items, oldest first, with their snooze and mute state. Activity's
// service hides snoozed and muted items.
func (r *ActivityRepository) Attention(ctx context.Context) ([]domain.AttentionItem, error) {
	return r.items(ctx, database.Tables(ctx, r.db).AttentionItems.Where(ant.IsNull(&models.AttentionItems.ClearedAt)).
		OrderBy(&models.AttentionItems.OpenedAt).ThenBy(&models.AttentionItems.ID))
}

func (r *ActivityRepository) ResolvedAttention(ctx context.Context, since time.Time) ([]domain.AttentionItem, error) {
	since = since.UTC()
	return r.items(ctx, database.Tables(ctx, r.db).AttentionItems.Where(
		ant.IsNotNull(&models.AttentionItems.ClearedEventID),
		ant.IsNull(&models.AttentionItems.DismissedAt),
		ant.Gte(&models.AttentionItems.ClearedAt, &since),
	).OrderByDesc(&models.AttentionItems.ClearedAt).ThenBy(&models.AttentionItems.ID))
}

func (r *ActivityRepository) items(ctx context.Context, q *ant.Query[models.AttentionRow]) ([]domain.AttentionItem, error) {
	rows, err := q.All(ctx)
	if err != nil {
		return nil, err
	}
	muted, err := ant.Pluck(ctx, database.Tables(ctx, r.db).AttentionMutes.Query(), &models.AttentionMutes.TitleID)
	if err != nil {
		return nil, err
	}
	items := make([]domain.AttentionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Item(row.TitleID != nil && slices.Contains(muted, *row.TitleID)))
	}
	return items, nil
}

func (r *ActivityRepository) TitleFailures(ctx context.Context, title domain.TitleID) ([]models.PipelineRow, error) {
	return r.pipelineRows(ctx, ant.Eq(&models.PipelineRows.TitleID, string(title)), ant.Eq(&models.PipelineRows.Failed, true))
}

func (r *ActivityRepository) OpenAttention(ctx context.Context, kind, ref string) (*models.AttentionRow, error) {
	open, err := database.Tables(ctx, r.db).AttentionItems.Where(
		ant.Eq(&models.AttentionItems.Kind, kind), ant.Eq(&models.AttentionItems.Ref, ref), ant.IsNull(&models.AttentionItems.ClearedAt),
	).First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return nil, nil
	}
	return open, err
}

func (r *ActivityRepository) AttentionItem(ctx context.Context, id string) (models.AttentionRow, error) {
	row, err := one(database.Tables(ctx, r.db).AttentionItems.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, domain.ErrAttentionNotFound
	}
	return row, err
}

func (r *ActivityRepository) AddAttention(ctx context.Context, row *models.AttentionRow) error {
	return database.Tables(ctx, r.db).AttentionItems.Insert(ctx, row)
}

func (r *ActivityRepository) SaveAttention(ctx context.Context, row *models.AttentionRow) error {
	return only(database.Tables(ctx, r.db).AttentionItems.Upsert(ctx, row, ant.OnConflict(&models.AttentionItems.ID)))
}

// ClearDismissed records that the problem of the dismissed items cleared, so Undo does not show them
// again. It returns how many items it changed.
func (r *ActivityRepository) ClearDismissed(ctx context.Context, kind, ref string, at time.Time) (int64, error) {
	at = at.UTC()
	return database.Tables(ctx, r.db).AttentionItems.Where(
		ant.Eq(&models.AttentionItems.Kind, kind), ant.Eq(&models.AttentionItems.Ref, ref),
		ant.IsNotNull(&models.AttentionItems.DismissedAt), ant.IsNull(&models.AttentionItems.ProblemClearedAt),
	).Update(ctx, ant.Set(&models.AttentionItems.ProblemClearedAt, &at))
}

func (r *ActivityRepository) OpenAttentionCount(ctx context.Context) (int, error) {
	count, err := database.Tables(ctx, r.db).AttentionItems.Where(ant.IsNull(&models.AttentionItems.ClearedAt)).Count(ctx)
	return int(count), err
}

func (r *ActivityRepository) Mute(ctx context.Context, title string, at time.Time) error {
	row := &models.AttentionMuteRow{TitleID: title, MutedAt: at.UTC()}
	return only(database.Tables(ctx, r.db).AttentionMutes.Upsert(ctx, row, ant.OnConflict(&models.AttentionMutes.TitleID).DoNothing()))
}

func (r *ActivityRepository) Unmute(ctx context.Context, title string) error {
	return only(database.Tables(ctx, r.db).AttentionMutes.Where(ant.Eq(&models.AttentionMutes.TitleID, title)).Delete(ctx))
}

// ResolveNotifications marks the notifications about (kind, ref) resolved.
func (r *ActivityRepository) ResolveNotifications(ctx context.Context, kind, ref string, at time.Time) error {
	at = at.UTC()
	return only(database.Tables(ctx, r.db).Notifications.Where(
		ant.Eq(&models.Notifications.AttentionKind, kind), ant.Eq(&models.Notifications.AttentionRef, ref), ant.IsNull(&models.Notifications.ResolvedAt),
	).Update(ctx, ant.Set(&models.Notifications.ResolvedAt, &at)))
}
