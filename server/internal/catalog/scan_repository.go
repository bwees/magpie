package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"magpie/internal/domain"

	"gorm.io/gorm"
)

const oldestFirst = "created_at, id"

type scanReviewRow struct {
	ID          string `gorm:"primaryKey"`
	FolderPath  string
	Kind        domain.MediaKind
	ParsedTitle string
	ParsedYear  *int
	TmdbHint    *domain.TmdbID
	Candidates  string
	State       ScanReviewState
	TitleID     *domain.TitleID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (scanReviewRow) TableName() string { return "catalog_scan_review" }

func (row scanReviewRow) review() (ScanReview, error) {
	var candidates []ScanCandidate
	if err := json.Unmarshal([]byte(row.Candidates), &candidates); err != nil {
		return ScanReview{}, fmt.Errorf("decoding candidates of scan review %s: %w", row.ID, err)
	}
	return ScanReview{
		ID: row.ID, Folder: row.FolderPath, Kind: row.Kind, ParsedTitle: row.ParsedTitle, ParsedYear: row.ParsedYear,
		TmdbHint: row.TmdbHint, Candidates: candidates, State: row.State, Title: row.TitleID, CreatedAt: row.CreatedAt.UTC(),
	}, nil
}

var errScanReviewMissing = errors.New("catalog: no scan review for that folder")

func (r *Repository) scanReviewByPath(ctx context.Context, path string) (scanReviewRow, error) {
	var row scanReviewRow
	err := r.db.Conn(ctx).Where("folder_path = ?", path).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return scanReviewRow{}, errScanReviewMissing
	}
	return row, err
}

func (r *Repository) scanReview(ctx context.Context, id string) (scanReviewRow, error) {
	var row scanReviewRow
	err := r.db.Conn(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return scanReviewRow{}, ErrScanReviewNotFound
	}
	return row, err
}

func (r *Repository) scanReviews(ctx context.Context, state ScanReviewState) ([]scanReviewRow, error) {
	var rows []scanReviewRow
	err := r.db.Conn(ctx).Where("state = ?", state).Order(oldestFirst).Find(&rows).Error
	return rows, err
}

func (r *Repository) insertScanReview(ctx context.Context, row scanReviewRow) error {
	return r.db.Conn(ctx).Create(&row).Error
}

// resolveScanReview moves a pending row to state; it reports false when the row isn't pending.
func (r *Repository) resolveScanReview(ctx context.Context, id string, state ScanReviewState, title *domain.TitleID, at time.Time) (bool, error) {
	result := r.db.Conn(ctx).Model(&scanReviewRow{}).Where("id = ? AND state = ?", id, ScanReviewPending).
		Updates(map[string]any{"state": state, "title_id": title, "updated_at": at})
	return result.RowsAffected > 0, result.Error
}

// forgetScanMatches drops the folders matched to a removed Title, so a later scan can match them again.
func (r *Repository) forgetScanMatches(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&scanReviewRow{}).Error
}
