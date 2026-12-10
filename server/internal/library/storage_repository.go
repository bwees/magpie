package library

import (
	"context"
	"time"

	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	allRows         = "1 = 1"
	watchBatchSize  = 500
	keepTitleSeason = "title_id = ? AND season = ?"
	keepTitle       = "title_id = ?"
)

type watchRow struct {
	MediaFileID  domain.MediaFileID `gorm:"primaryKey"`
	UserID       string             `gorm:"primaryKey"`
	Played       bool
	PlayCount    int
	LastPlayedAt *time.Time
}

func (watchRow) TableName() string { return "library_watch_history" }

type keepRow struct {
	TitleID domain.TitleID `gorm:"primaryKey"`
	Season  int            `gorm:"primaryKey"`
	KeptAt  time.Time
}

func (keepRow) TableName() string { return "library_storage_keeps" }

// keepKey is a kept movie or season; season is wholeTitle for a movie or a whole series.
type keepKey struct {
	Title  domain.TitleID
	Season int
}

func (r *Repository) watchHistory(ctx context.Context) (map[domain.MediaFileID][]watchRow, error) {
	var rows []watchRow
	if err := r.db.Read(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	byFile := map[domain.MediaFileID][]watchRow{}
	for _, row := range rows {
		byFile[row.MediaFileID] = append(byFile[row.MediaFileID], row)
	}
	return byFile, nil
}

func (r *Repository) keeps(ctx context.Context) (map[keepKey]bool, error) {
	var rows []keepRow
	if err := r.db.Read(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	kept := make(map[keepKey]bool, len(rows))
	for _, row := range rows {
		kept[keepKey{Title: row.TitleID, Season: row.Season}] = true
	}
	return kept, nil
}

// filePaths maps every media file's path to its ID.
func (r *Repository) filePaths(ctx context.Context) (map[string]domain.MediaFileID, error) {
	var rows []mediaFileRow
	if err := r.db.Read(ctx).Select("id", "path").Find(&rows).Error; err != nil {
		return nil, err
	}
	paths := make(map[string]domain.MediaFileID, len(rows))
	for _, row := range rows {
		paths[row.Path] = row.ID
	}
	return paths, nil
}

func replaceWatchHistory(tx *gorm.DB, rows []watchRow) error {
	if err := tx.Where(allRows).Delete(&watchRow{}).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.CreateInBatches(rows, watchBatchSize).Error
}

func isKept(tx *gorm.DB, key keepKey) (bool, error) {
	var count int64
	err := tx.Model(&keepRow{}).Where(keepTitleSeason, key.Title, key.Season).Count(&count).Error
	return count > 0, err
}

// clearKeeps shows every season of a title in the suggestions again.
func clearKeeps(tx *gorm.DB, title domain.TitleID) error {
	return tx.Where(keepTitle, title).Delete(&keepRow{}).Error
}

func setKeep(tx *gorm.DB, key keepKey, kept bool, at time.Time) error {
	if !kept {
		return tx.Where(keepTitleSeason, key.Title, key.Season).Delete(&keepRow{}).Error
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&keepRow{TitleID: key.Title, Season: key.Season, KeptAt: at}).Error
}
