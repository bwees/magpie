package repositories

import (
	"context"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	AllRows         = "1 = 1"
	watchBatchSize  = 500
	keepTitleSeason = "title_id = ? AND season = ?"
	KeepTitle       = "title_id = ?"
)

// KeepKey is a kept movie or season; season is wholeTitle for a movie or a whole series.
type KeepKey struct {
	Title  domain.TitleID
	Season int
}

func (r *LibraryRepository) WatchHistory(ctx context.Context) (map[domain.MediaFileID][]models.WatchRow, error) {
	var rows []models.WatchRow
	if err := r.db.Conn(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	byFile := map[domain.MediaFileID][]models.WatchRow{}
	for _, row := range rows {
		byFile[row.MediaFileID] = append(byFile[row.MediaFileID], row)
	}
	return byFile, nil
}

func (r *LibraryRepository) Keeps(ctx context.Context) (map[KeepKey]bool, error) {
	var rows []models.KeepRow
	if err := r.db.Conn(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	kept := make(map[KeepKey]bool, len(rows))
	for _, row := range rows {
		kept[KeepKey{Title: row.TitleID, Season: row.Season}] = true
	}
	return kept, nil
}

// FilePaths maps every media file's path to its ID.
func (r *LibraryRepository) FilePaths(ctx context.Context) (map[string]domain.MediaFileID, error) {
	var rows []models.MediaFileRow
	if err := r.db.Conn(ctx).Select("id", "path").Find(&rows).Error; err != nil {
		return nil, err
	}
	paths := make(map[string]domain.MediaFileID, len(rows))
	for _, row := range rows {
		paths[row.Path] = row.ID
	}
	return paths, nil
}

func ReplaceWatchHistory(tx *gorm.DB, rows []models.WatchRow) error {
	if err := tx.Where(AllRows).Delete(&models.WatchRow{}).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.CreateInBatches(rows, watchBatchSize).Error
}

func IsKept(tx *gorm.DB, key KeepKey) (bool, error) {
	var count int64
	err := tx.Model(&models.KeepRow{}).Where(keepTitleSeason, key.Title, key.Season).Count(&count).Error
	return count > 0, err
}

// ClearKeeps shows every season of a title in the suggestions again.
func ClearKeeps(tx *gorm.DB, title domain.TitleID) error {
	return tx.Where(KeepTitle, title).Delete(&models.KeepRow{}).Error
}

func SetKeep(tx *gorm.DB, key KeepKey, kept bool, at time.Time) error {
	if !kept {
		return tx.Where(keepTitleSeason, key.Title, key.Season).Delete(&models.KeepRow{}).Error
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.KeepRow{TitleID: key.Title, Season: key.Season, KeptAt: at}).Error
}
