package repositories

import (
	"context"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
)

const oldestFirst = "created_at, id"

func (r *CatalogRepository) ScanReviewByPath(ctx context.Context, path string) (models.ScanReviewRow, error) {
	var row models.ScanReviewRow
	err := first(r.db.Conn(ctx).Where("folder_path = ?", path), &row, domain.ErrScanReviewNotFound)
	return row, err
}

func (r *CatalogRepository) ScanReview(ctx context.Context, id string) (models.ScanReviewRow, error) {
	var row models.ScanReviewRow
	err := first(r.db.Conn(ctx).Where("id = ?", id), &row, domain.ErrScanReviewNotFound)
	return row, err
}

func (r *CatalogRepository) ScanReviews(ctx context.Context, state domain.ScanReviewState) ([]models.ScanReviewRow, error) {
	var rows []models.ScanReviewRow
	err := r.db.Conn(ctx).Where("state = ?", state).Order(oldestFirst).Find(&rows).Error
	return rows, err
}

func (r *CatalogRepository) InsertScanReview(ctx context.Context, row models.ScanReviewRow) error {
	return r.db.Conn(ctx).Create(&row).Error
}

// ResolveScanReview moves a pending row to state; it reports false when the row isn't pending.
func (r *CatalogRepository) ResolveScanReview(ctx context.Context, id string, state domain.ScanReviewState, title *domain.TitleID, at time.Time) (bool, error) {
	result := r.db.Conn(ctx).Model(&models.ScanReviewRow{}).Where("id = ? AND state = ?", id, domain.ScanReviewPending).
		Updates(map[string]any{"state": state, "title_id": title, "updated_at": at})
	return result.RowsAffected > 0, result.Error
}

// ForgetScanMatches drops the folders matched to a removed Title, so a later scan can match them again.
func (r *CatalogRepository) ForgetScanMatches(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.ScanReviewRow{}).Error
}
