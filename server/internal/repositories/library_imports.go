package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrImportNotFound = apperr.New(apperr.KindNotFound, "import_not_found", "no such import")

// InsertImport stores a new pending import. It reports false when the download already has one.
func InsertImport(tx *gorm.DB, completed events.DownloadCompleted, now time.Time) (bool, error) {
	payload, err := json.Marshal(completed)
	if err != nil {
		return false, err
	}
	row := models.ImportRow{
		DownloadID: completed.Download, TitleID: completed.Title, ReleaseName: completed.ReleaseName,
		Status: domain.ImportPending, Payload: string(payload), Files: emptyJSONList, CreatedAt: now, UpdatedAt: now,
	}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	return result.RowsAffected > 0, result.Error
}

const emptyJSONList = "[]"

func (r *LibraryRepository) Import(ctx context.Context, id domain.DownloadID) (events.Import, error) {
	return ImportIn(r.db.Conn(ctx), id)
}

func ImportIn(conn *gorm.DB, id domain.DownloadID) (events.Import, error) {
	var rows []models.ImportRow
	if err := conn.Where("download_id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return events.Import{}, err
	}
	if len(rows) == 0 {
		return events.Import{}, ErrImportNotFound
	}
	return rows[0].Imp()
}

// Imports lists imports in the given statuses, most recently changed first.
func (r *LibraryRepository) Imports(ctx context.Context, statuses []domain.ImportStatus) ([]events.Import, error) {
	var rows []models.ImportRow
	if err := r.db.Conn(ctx).Where("status IN ?", statuses).Order("updated_at DESC, download_id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	imports := make([]events.Import, 0, len(rows))
	for _, row := range rows {
		imp, err := row.Imp()
		if err != nil {
			return nil, err
		}
		imports = append(imports, imp)
	}
	return imports, nil
}

// MoveImport changes an import only while it is in one of from, and reports whether it changed.
func MoveImport(tx *gorm.DB, id domain.DownloadID, from []domain.ImportStatus, changes map[string]any) (bool, error) {
	result := tx.Model(&models.ImportRow{}).Where("download_id = ? AND status IN ?", id, from).Updates(changes)
	return result.RowsAffected > 0, result.Error
}

func EncodeFiles(files []domain.ImportFile) (string, error) {
	encoded, err := json.Marshal(files)
	return string(encoded), err
}

func EncodeMapping(mapping []domain.FileMapping) (*string, error) {
	if mapping == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(mapping)
	text := string(encoded)
	return &text, err
}
