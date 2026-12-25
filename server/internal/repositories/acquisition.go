package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AcquisitionRepository is Acquisition's data access.
type AcquisitionRepository struct {
	DB *database.DB
}

func NewAcquisitionRepository(d *database.DB) *AcquisitionRepository {
	return &AcquisitionRepository{DB: d}
}

// Indexers lists stored indexers by name, gone ones included only when asked.
func (r *AcquisitionRepository) Indexers(ctx context.Context, includeGone bool) ([]domain.Indexer, error) {
	query := r.DB.Conn(ctx).Order("name COLLATE NOCASE, prowlarr_id")
	if !includeGone {
		query = query.Where("status <> ?", domain.IndexerGone)
	}
	var rows []models.IndexerRow
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	return fromRows(rows)
}

func (r *AcquisitionRepository) Indexer(ctx context.Context, prowlarrID int) (domain.Indexer, error) {
	var row models.IndexerRow
	err := r.DB.Conn(ctx).Where("prowlarr_id = ?", prowlarrID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Indexer{}, domain.ErrIndexerNotFound.With("no indexer %d", prowlarrID)
	}
	if err != nil {
		return domain.Indexer{}, err
	}
	return row.Indexer()
}

// ApplyIndexerSync reads every stored indexer and saves what merge returns, in one transaction.
func (r *AcquisitionRepository) ApplyIndexerSync(ctx context.Context, merge func([]domain.Indexer) []domain.Indexer) error {
	return r.DB.Write(ctx, func(ctx context.Context) error {
		var rows []models.IndexerRow
		if err := r.DB.Conn(ctx).Find(&rows).Error; err != nil {
			return err
		}
		stored, err := fromRows(rows)
		if err != nil {
			return err
		}
		changed := merge(stored)
		if len(changed) == 0 {
			return nil
		}
		save := make([]models.IndexerRow, 0, len(changed))
		for _, ix := range changed {
			row, err := toRow(ix)
			if err != nil {
				return err
			}
			save = append(save, row)
		}
		return r.DB.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&save).Error
	})
}

// UpdateIndexerSettings replaces Magpie's settings for one indexer and returns it.
func (r *AcquisitionRepository) UpdateIndexerSettings(ctx context.Context, prowlarrID int, s domain.IndexerSettings) (domain.Indexer, error) {
	err := r.DB.Write(ctx, func(ctx context.Context) error {
		result := r.DB.Conn(ctx).Model(&models.IndexerRow{}).Where("prowlarr_id = ?", prowlarrID).Updates(map[string]any{
			"priority":              s.Priority,
			"min_seeders":           s.MinSeeders,
			"seeding_mode_override": s.SeedingOverride,
			"seed_ratio":            s.SeedRatio,
			"seed_days":             s.SeedDays,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domain.ErrIndexerNotFound.With("no indexer %d", prowlarrID)
		}
		return nil
	})
	if err != nil {
		return domain.Indexer{}, err
	}
	return r.Indexer(ctx, prowlarrID)
}

func fromRows(rows []models.IndexerRow) ([]domain.Indexer, error) {
	list := make([]domain.Indexer, 0, len(rows))
	for _, row := range rows {
		ix, err := row.Indexer()
		if err != nil {
			return nil, err
		}
		list = append(list, ix)
	}
	return list, nil
}

func toRow(ix domain.Indexer) (models.IndexerRow, error) {
	caps, err := json.Marshal(ix.Caps)
	if err != nil {
		return models.IndexerRow{}, fmt.Errorf("encoding caps of indexer %d: %w", ix.ProwlarrID, err)
	}
	return models.IndexerRow{
		ProwlarrID:          ix.ProwlarrID,
		Name:                ix.Name,
		Privacy:             ix.Privacy,
		Caps:                string(caps),
		Status:              ix.Status,
		LastError:           ix.LastError,
		FailingSince:        ix.FailingSince,
		AverageResponseMs:   ix.AverageResponse.Milliseconds(),
		LastOKAt:            ix.LastOKAt,
		SyncedAt:            ix.SyncedAt,
		Priority:            ix.Settings.Priority,
		MinSeeders:          ix.Settings.MinSeeders,
		SeedingModeOverride: ix.Settings.SeedingOverride,
		SeedRatio:           ix.Settings.SeedRatio,
		SeedDays:            ix.Settings.SeedDays,
	}, nil
}
