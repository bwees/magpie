package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// ScanFolderFound: reported to Catalog, waiting for a match.
	ScanFolderFound domain.ScanFolderStatus = "FOUND"
	// ScanFolderLinked: its videos are media files of the matched title.
	ScanFolderLinked domain.ScanFolderStatus = "LINKED"
	// ScanFolderIgnored: matched, but it holds no playable video.
	ScanFolderIgnored domain.ScanFolderStatus = "IGNORED"
)

var ErrScanFolderMissing = errors.New("library: no scan folder at that path")

func ScanFolderIn(conn *gorm.DB, path string) (models.ScanFolderRow, error) {
	var row models.ScanFolderRow
	err := conn.Where("path = ?", path).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.ScanFolderRow{}, ErrScanFolderMissing
	}
	return row, err
}

func (r *LibraryRepository) ScanFolders(ctx context.Context) ([]models.ScanFolderRow, error) {
	var rows []models.ScanFolderRow
	err := r.db.Conn(ctx).Order("path").Find(&rows).Error
	return rows, err
}

// SaveScanFolder inserts the row, or updates its status and title while keeping when it was first found.
func SaveScanFolder(tx *gorm.DB, row models.ScanFolderRow) error {
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "path"}},
		DoUpdates: clause.AssignmentColumns([]string{"root_folder_id", "kind", "status", "title_id", "updated_at"}),
	}).Create(&row).Error
}

func SetScanFolderStatus(tx *gorm.DB, path string, status domain.ScanFolderStatus, at time.Time) error {
	return tx.Model(&models.ScanFolderRow{}).Where("path = ?", path).Updates(map[string]any{"status": status, "updated_at": at}).Error
}

// ScanCounts are the scan folders by status.
type ScanCounts struct {
	Found, Linked, Ignored int
}

func (r *LibraryRepository) ScanCounts(ctx context.Context) (ScanCounts, error) {
	var rows []struct {
		Status domain.ScanFolderStatus
		Count  int
	}
	err := r.db.Conn(ctx).Model(&models.ScanFolderRow{}).Select("status, COUNT(*) AS count").Group("status").Scan(&rows).Error
	var counts ScanCounts
	for _, row := range rows {
		counts.Found += row.Count
		switch row.Status {
		case ScanFolderLinked:
			counts.Linked = row.Count
		case ScanFolderIgnored:
			counts.Ignored = row.Count
		}
	}
	return counts, err
}

// MediaFilePaths are the paths of every media file, for telling which folders already hold the library's files.
func (r *LibraryRepository) MediaFilePaths(ctx context.Context) ([]string, error) {
	var paths []string
	err := r.db.Conn(ctx).Model(&models.MediaFileRow{}).Pluck("path", &paths).Error
	return paths, err
}

// RenameProblems are the reasons a title's files kept their old names after a renumbering, by file.
func (r *LibraryRepository) RenameProblems(ctx context.Context, title domain.TitleID) (map[domain.MediaFileID]string, error) {
	var rows []struct {
		ID            domain.MediaFileID
		RenameProblem string
	}
	err := r.db.Conn(ctx).Model(&models.MediaFileRow{}).Select("id, rename_problem").
		Where("title_id = ? AND rename_problem <> ''", title).Scan(&rows).Error
	problems := make(map[domain.MediaFileID]string, len(rows))
	for _, row := range rows {
		problems[row.ID] = row.RenameProblem
	}
	return problems, err
}

func FlagRenameProblem(tx *gorm.DB, id domain.MediaFileID, problem string) error {
	return tx.Model(&models.MediaFileRow{}).Where("id = ?", id).Update("rename_problem", problem).Error
}

// MoveMediaFile records a renamed file's new path and episode numbers and clears any earlier rename problem.
func MoveMediaFile(tx *gorm.DB, id domain.MediaFileID, path, etag string, episodes []domain.EpisodeRef) error {
	err := tx.Model(&models.MediaFileRow{}).Where("id = ?", id).
		Updates(map[string]any{"path": path, "etag": etag, "rename_problem": ""}).Error
	if err != nil {
		return err
	}
	if err := tx.Where("media_file_id = ?", id).Delete(&models.MediaFileEpisodeRow{}).Error; err != nil {
		return err
	}
	for _, ref := range episodes {
		row := models.MediaFileEpisodeRow{MediaFileID: id, EpisodeID: ref.Episode, Season: ref.Season, Number: ref.Number}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}
