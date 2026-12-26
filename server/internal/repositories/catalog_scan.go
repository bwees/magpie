package repositories

import (
	"context"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

func (r *CatalogRepository) ScanReviewByPath(ctx context.Context, path string) (models.ScanReviewRow, error) {
	row, err := one(database.Tables(ctx, r.db).ScanReviews.Where(ant.Eq(&models.ScanReviews.FolderPath, path)).First(ctx))
	return row, named(err, domain.ErrScanReviewNotFound)
}

func (r *CatalogRepository) ScanReview(ctx context.Context, id string) (models.ScanReviewRow, error) {
	row, err := one(database.Tables(ctx, r.db).ScanReviews.Find(ctx, id))
	return row, named(err, domain.ErrScanReviewNotFound)
}

func (r *CatalogRepository) ScanReviews(ctx context.Context, state domain.ScanReviewState) ([]models.ScanReviewRow, error) {
	return all(database.Tables(ctx, r.db).ScanReviews.Where(ant.Eq(&models.ScanReviews.State, state)).
		OrderBy(&models.ScanReviews.CreatedAt).ThenBy(&models.ScanReviews.ID).All(ctx))
}

func (r *CatalogRepository) InsertScanReview(ctx context.Context, row models.ScanReviewRow) error {
	return database.Tables(ctx, r.db).ScanReviews.Insert(ctx, &row)
}

// ResolveScanReview moves a pending row to state; it reports false when the row isn't pending.
func (r *CatalogRepository) ResolveScanReview(ctx context.Context, id string, state domain.ScanReviewState, title *domain.TitleID, at time.Time) (bool, error) {
	resolved, err := database.Tables(ctx, r.db).ScanReviews.
		Where(ant.Eq(&models.ScanReviews.ID, id), ant.Eq(&models.ScanReviews.State, domain.ScanReviewPending)).
		Update(ctx, ant.Set(&models.ScanReviews.State, state), ant.Set(&models.ScanReviews.TitleID, title), ant.Set(&models.ScanReviews.UpdatedAt, at))
	return resolved > 0, err
}

// ForgetScanMatches drops the folders matched to a removed Title, so a later scan can match them again.
func (r *CatalogRepository) ForgetScanMatches(ctx context.Context, title domain.TitleID) error {
	return only(database.Tables(ctx, r.db).ScanReviews.Where(ant.Eq(&models.ScanReviews.TitleID, &title)).Delete(ctx))
}
