package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func toFileScoreRow(f domain.FileScore, at time.Time) (models.FileScoreRow, error) {
	episodes, err := json.Marshal(utils.NonNil(f.Episodes))
	if err != nil {
		return models.FileScoreRow{}, err
	}
	quality, err := json.Marshal(f.Quality)
	if err != nil {
		return models.FileScoreRow{}, err
	}
	return models.FileScoreRow{
		MediaFileID: f.File, TitleID: f.Title, EpisodeIDs: string(episodes), Quality: string(quality),
		ReleaseName: f.ReleaseName, Path: f.Path, SizeBytes: f.SizeBytes, CFScore: f.CFScore, ProfileID: f.Profile,
		CutoffMet: f.CutoffMet, Transcoded: f.Transcoded, Origin: f.Origin, EvaluatedAt: at,
	}, nil
}

func fileScoresWhere(conn *gorm.DB, where string, args ...any) ([]domain.FileScore, error) {
	var rows []models.FileScoreRow
	if err := conn.Where(where, args...).Order("media_file_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	scores := make([]domain.FileScore, 0, len(rows))
	for _, row := range rows {
		s, err := row.Score()
		if err != nil {
			return nil, err
		}
		scores = append(scores, s)
	}
	return scores, nil
}

// LoadFileScore reports false when Acquisition has no score for the file.
func LoadFileScore(conn *gorm.DB, id domain.MediaFileID) (domain.FileScore, bool, error) {
	scores, err := fileScoresWhere(conn, "media_file_id = ?", id)
	if err != nil || len(scores) == 0 {
		return domain.FileScore{}, false, err
	}
	return scores[0], true, nil
}

func TitleFileScores(conn *gorm.DB, title domain.TitleID) ([]domain.FileScore, error) {
	return fileScoresWhere(conn, "title_id = ?", title)
}

func SaveFileScore(tx *gorm.DB, f domain.FileScore, at time.Time) error {
	row, err := toFileScoreRow(f, at)
	if err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func DeleteFileScore(tx *gorm.DB, id domain.MediaFileID) error {
	return tx.Where("media_file_id = ?", id).Delete(&models.FileScoreRow{}).Error
}

func MarkFileTranscoded(tx *gorm.DB, id domain.MediaFileID) error {
	return tx.Model(&models.FileScoreRow{}).Where("media_file_id = ?", id).Update("transcoded", true).Error
}

// ScoredTitles lists the titles with scored files evaluated under profile, or every scored title when profile is empty.
func ScoredTitles(conn *gorm.DB, profile domain.ProfileID) ([]domain.TitleID, error) {
	query := conn.Model(&models.FileScoreRow{}).Distinct("title_id").Order("title_id")
	if profile != "" {
		query = query.Where("profile_id = ?", profile)
	}
	var titles []domain.TitleID
	return titles, query.Pluck("title_id", &titles).Error
}

// UpgradableFileScores are a title's files below the cutoff that may still be upgraded: not transcoded, and
// under a profile that allows upgrades.
func UpgradableFileScores(conn *gorm.DB, title domain.TitleID) ([]domain.FileScore, error) {
	return fileScoresWhere(conn, "title_id = ? AND cutoff_met = ? AND transcoded = ? AND profile_id IN (?)",
		title, false, false, conn.Model(&models.ProfileRow{}).Select("id").Where("upgrade_allowed = ?", true))
}

// cutoffStatus is what the title page shows for a file. Upgrades stop once it is transcoded or when its
// profile doesn't allow them.
func cutoffStatus(conn *gorm.DB, f domain.FileScore) (domain.CutoffStatus, error) {
	var allowed []bool
	if err := conn.Model(&models.ProfileRow{}).Where("id = ?", f.Profile).Limit(1).Pluck("upgrade_allowed", &allowed).Error; err != nil {
		return domain.CutoffStatus{}, err
	}
	return domain.CutoffStatus{
		File: f.File, Quality: f.Quality, CFScore: f.CFScore, CutoffMet: f.CutoffMet,
		UpgradesAllowed: !f.Transcoded && len(allowed) > 0 && allowed[0],
	}, nil
}

func (r *AcquisitionRepository) CutoffStatus(ctx context.Context, file domain.MediaFileID) (domain.CutoffStatus, error) {
	conn := r.DB.Conn(ctx)
	f, found, err := LoadFileScore(conn, file)
	if err != nil {
		return domain.CutoffStatus{}, err
	}
	if !found {
		return domain.CutoffStatus{}, apperr.ErrNotFound
	}
	return cutoffStatus(conn, f)
}

// CutoffStatuses is CutoffStatus for every scored file of a title.
func (r *AcquisitionRepository) CutoffStatuses(ctx context.Context, title domain.TitleID) ([]domain.CutoffStatus, error) {
	conn := r.DB.Conn(ctx)
	scores, err := TitleFileScores(conn, title)
	if err != nil {
		return nil, err
	}
	statuses := make([]domain.CutoffStatus, 0, len(scores))
	for _, f := range scores {
		s, err := cutoffStatus(conn, f)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, s)
	}
	return statuses, nil
}
