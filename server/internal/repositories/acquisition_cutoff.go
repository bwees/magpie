package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"github.com/skudra-go/ant"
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

func (r *AcquisitionRepository) fileScores(ctx context.Context, which ...ant.Cond) ([]domain.FileScore, error) {
	rows, err := database.Tables(ctx, r.db).FileScores.Where(which...).OrderBy(&models.FileScores.MediaFileID).All(ctx)
	if err != nil {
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

// FileScore returns apperr.ErrNotFound when Acquisition has no score for the file.
func (r *AcquisitionRepository) FileScore(ctx context.Context, id domain.MediaFileID) (domain.FileScore, error) {
	row, err := one(database.Tables(ctx, r.db).FileScores.Find(ctx, id))
	if err != nil {
		return domain.FileScore{}, err
	}
	return row.Score()
}

func (r *AcquisitionRepository) TitleFileScores(ctx context.Context, title domain.TitleID) ([]domain.FileScore, error) {
	return r.fileScores(ctx, ant.Eq(&models.FileScores.TitleID, title))
}

func (r *AcquisitionRepository) SaveFileScore(ctx context.Context, f domain.FileScore, at time.Time) error {
	row, err := toFileScoreRow(f, at)
	if err != nil {
		return err
	}
	return only(database.Tables(ctx, r.db).FileScores.Upsert(ctx, &row, ant.OnConflict(&models.FileScores.MediaFileID)))
}

func (r *AcquisitionRepository) DeleteFileScore(ctx context.Context, id domain.MediaFileID) error {
	return only(database.Tables(ctx, r.db).FileScores.Where(ant.Eq(&models.FileScores.MediaFileID, id)).Delete(ctx))
}

func (r *AcquisitionRepository) MarkFileTranscoded(ctx context.Context, id domain.MediaFileID) error {
	return only(database.Tables(ctx, r.db).FileScores.Where(ant.Eq(&models.FileScores.MediaFileID, id)).Update(ctx, ant.Set(&models.FileScores.Transcoded, true)))
}

// ScoredTitles lists the titles with scored files evaluated under profile, or every scored title when profile is empty.
func (r *AcquisitionRepository) ScoredTitles(ctx context.Context, profile domain.ProfileID) ([]domain.TitleID, error) {
	query := database.Tables(ctx, r.db).FileScores.Distinct().OrderBy(&models.FileScores.TitleID)
	if profile != "" {
		query = query.Where(ant.Eq(&models.FileScores.ProfileID, profile))
	}
	return ant.Pluck(ctx, query, &models.FileScores.TitleID)
}

// UpgradableFileScores are a title's files below the cutoff that may still be upgraded: not transcoded, and
// under a profile that allows upgrades.
func (r *AcquisitionRepository) UpgradableFileScores(ctx context.Context, title domain.TitleID) ([]domain.FileScore, error) {
	upgradable := database.Tables(ctx, r.db).Profiles.Where(ant.Eq(&models.Profiles.UpgradeAllowed, true))
	return r.fileScores(ctx,
		ant.Eq(&models.FileScores.TitleID, title),
		ant.Eq(&models.FileScores.CutoffMet, false),
		ant.Eq(&models.FileScores.Transcoded, false),
		ant.InSub(&models.FileScores.ProfileID, ant.SubOf(upgradable, &models.Profiles.ID)),
	)
}

// cutoffStatus is what the title page shows for a file. Upgrades stop once it is transcoded or when its
// profile doesn't allow them.
func (r *AcquisitionRepository) cutoffStatus(ctx context.Context, f domain.FileScore) (domain.CutoffStatus, error) {
	allowed, err := database.Tables(ctx, r.db).Profiles.Where(ant.Eq(&models.Profiles.ID, f.Profile), ant.Eq(&models.Profiles.UpgradeAllowed, true)).Exists(ctx)
	return domain.CutoffStatus{
		File: f.File, Quality: f.Quality, CFScore: f.CFScore, CutoffMet: f.CutoffMet, UpgradesAllowed: !f.Transcoded && allowed,
	}, err
}

// CutoffStatuses is the cutoff status of every scored file of a title.
func (r *AcquisitionRepository) CutoffStatuses(ctx context.Context, title domain.TitleID) ([]domain.CutoffStatus, error) {
	scores, err := r.TitleFileScores(ctx, title)
	if err != nil {
		return nil, err
	}
	statuses := make([]domain.CutoffStatus, 0, len(scores))
	for _, f := range scores {
		s, err := r.cutoffStatus(ctx, f)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, s)
	}
	return statuses, nil
}
