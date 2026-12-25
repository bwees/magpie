package repositories

import (
	"context"
	"encoding/json"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrDownloadNotFound is an unknown download ID.
var ErrDownloadNotFound = apperr.New(apperr.KindNotFound, "download_not_found", "No such download")

func InsertDownload(tx *gorm.DB, d domain.TrackedDownload) error {
	row, err := toDownloadRow(d)
	if err != nil {
		return err
	}
	return tx.Create(&row).Error
}

func toDownloadRow(d domain.TrackedDownload) (models.DownloadRow, error) {
	episodes, err := json.Marshal(utils.NonNil(d.Episodes))
	if err != nil {
		return models.DownloadRow{}, err
	}
	quality, err := json.Marshal(d.Quality)
	if err != nil {
		return models.DownloadRow{}, err
	}
	return models.DownloadRow{
		ID: d.ID, TitleID: d.Title, EpisodeIDs: string(episodes), SearchID: d.Search, ReleaseID: d.Release,
		ReleaseName: d.ReleaseName, IndexerID: d.IndexerID, Indexer: d.Indexer, InfoHash: d.InfoHash,
		QbitHash: d.QbitHash, Quality: string(quality), CFScore: d.CFScore, SizeBytes: d.SizeBytes, State: d.State,
		Progress: d.Progress, SeedingMode: d.SeedingMode, Trigger: d.Trigger, Override: d.Override,
		Failure: d.Failure, GrabbedAt: d.GrabbedAt, CompletedAt: d.CompletedAt, RemovedAt: d.RemovedAt,
	}, nil
}

func downloadsFrom(rows []models.DownloadRow) ([]domain.TrackedDownload, error) {
	list := make([]domain.TrackedDownload, 0, len(rows))
	for _, row := range rows {
		d, err := row.Download()
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, nil
}

// Download returns one download. ErrDownloadNotFound for an unknown ID.
func (r *AcquisitionRepository) Download(ctx context.Context, id domain.DownloadID) (domain.TrackedDownload, error) {
	var rows []models.DownloadRow
	if err := r.DB.Conn(ctx).Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return domain.TrackedDownload{}, err
	}
	if len(rows) == 0 {
		return domain.TrackedDownload{}, ErrDownloadNotFound
	}
	return rows[0].Download()
}

// ActiveDownloadsRow lists downloads still in qBittorrent, newest first.
func (r *AcquisitionRepository) ActiveDownloadsRow(ctx context.Context) ([]domain.TrackedDownload, error) {
	var rows []models.DownloadRow
	if err := r.DB.Conn(ctx).Where("removed_at IS NULL").Order("grabbed_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return downloadsFrom(rows)
}

// TitleDownloads lists every download of a title, removed ones included, newest first.
func (r *AcquisitionRepository) TitleDownloads(ctx context.Context, title domain.TitleID) ([]domain.TrackedDownload, error) {
	var rows []models.DownloadRow
	if err := r.DB.Conn(ctx).Where("title_id = ?", title).Order("grabbed_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return downloadsFrom(rows)
}

func (r *AcquisitionRepository) HasActiveDownloads(ctx context.Context) (bool, error) {
	var found int64
	err := r.DB.Conn(ctx).Model(&models.DownloadRow{}).Where("removed_at IS NULL AND state NOT IN ?", domain.FinishedStates).Limit(1).Count(&found).Error
	return found > 0, err
}

// DownloadMarks reads the stored progress marks of some downloads.
func (r *AcquisitionRepository) DownloadMarks(ctx context.Context, ids []domain.DownloadID) (map[domain.DownloadID]domain.ProgressMark, error) {
	var rows []models.DownloadMarkRow
	if err := r.DB.Conn(ctx).Where("download_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	marks := make(map[domain.DownloadID]domain.ProgressMark, len(rows))
	for _, row := range rows {
		marks[row.DownloadID] = domain.ProgressMark{Progress: row.Progress, At: row.At}
	}
	return marks, nil
}

// SaveDownloadMarks stores marks and drops those of downloads no longer fetching.
func (r *AcquisitionRepository) SaveDownloadMarks(ctx context.Context, marks map[domain.DownloadID]domain.ProgressMark) error {
	rows := make([]models.DownloadMarkRow, 0, len(marks))
	for id, mark := range marks {
		rows = append(rows, models.DownloadMarkRow{DownloadID: id, Progress: mark.Progress, At: mark.At.UTC()})
	}
	return r.DB.Write(ctx, func(ctx context.Context) error {
		if err := r.DB.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&rows).Error; err != nil {
			return err
		}
		fetching := r.DB.Conn(ctx).Model(&models.DownloadRow{}).Select("id").Where("removed_at IS NULL AND state IN ?", domain.FetchingStates)
		return r.DB.Conn(ctx).Where("download_id NOT IN (?)", fetching).Delete(&models.DownloadMarkRow{}).Error
	})
}

// MoveDownload changes a download's state only while it is still in one of from, so a repeated
// check can't apply the same change twice. It reports whether the row changed.
func MoveDownload(tx *gorm.DB, id domain.DownloadID, from []domain.DownloadState, changes map[string]any) (bool, error) {
	result := tx.Model(&models.DownloadRow{}).Where("id = ? AND removed_at IS NULL AND state IN ?", id, from).Updates(changes)
	return result.RowsAffected > 0, result.Error
}

// ActiveDownloads lists downloads not yet removed from qBittorrent, newest first.
func (r *AcquisitionRepository) ActiveDownloads(ctx context.Context) ([]domain.Download, error) {
	list, err := r.ActiveDownloadsRow(ctx)
	return publicDownloads(list), err
}

// DownloadsForTitle lists every download of a title, including removed ones, newest first.
func (r *AcquisitionRepository) DownloadsForTitle(ctx context.Context, title domain.TitleID) ([]domain.Download, error) {
	list, err := r.TitleDownloads(ctx, title)
	return publicDownloads(list), err
}

func publicDownloads(list []domain.TrackedDownload) []domain.Download {
	out := make([]domain.Download, 0, len(list))
	for _, d := range list {
		out = append(out, d.Download)
	}
	return out
}
