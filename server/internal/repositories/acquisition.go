package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// AcquisitionRepository is Acquisition's data access.
type AcquisitionRepository struct {
	db *database.DB
}

func NewAcquisitionRepository(d *database.DB) *AcquisitionRepository {
	return &AcquisitionRepository{db: d}
}

// Indexers lists stored indexers by name, gone ones included only when asked.
func (r *AcquisitionRepository) Indexers(ctx context.Context, includeGone bool) ([]domain.Indexer, error) {
	query := database.Tables(ctx, r.db).Indexers.Order(ant.Collate(&models.Indexers.Name, ignoreCase).Asc()).ThenBy(&models.Indexers.ProwlarrID)
	if !includeGone {
		query = query.Where(ant.Ne(&models.Indexers.Status, domain.IndexerGone))
	}
	return indexersFrom(query.All(ctx))
}

func (r *AcquisitionRepository) Indexer(ctx context.Context, prowlarrID int) (domain.Indexer, error) {
	row, err := one(database.Tables(ctx, r.db).Indexers.Find(ctx, prowlarrID))
	if errors.Is(err, apperr.ErrNotFound) {
		return domain.Indexer{}, domain.ErrIndexerNotFound.With("no indexer %d", prowlarrID)
	}
	if err != nil {
		return domain.Indexer{}, err
	}
	return row.Indexer()
}

// ApplyIndexerSync reads every stored indexer and saves what merge returns, in one transaction.
func (r *AcquisitionRepository) ApplyIndexerSync(ctx context.Context, merge func([]domain.Indexer) []domain.Indexer) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		indexers := &database.Tables(ctx, r.db).Indexers
		stored, err := indexersFrom(indexers.All(ctx))
		if err != nil {
			return err
		}
		changed := merge(stored)
		save := make([]*models.IndexerRow, 0, len(changed))
		for _, ix := range changed {
			row, err := toRow(ix)
			if err != nil {
				return err
			}
			save = append(save, &row)
		}
		return only(indexers.InsertMany(ctx, save, ant.WithConflict(ant.OnConflict(&models.Indexers.ProwlarrID))))
	})
}

// UpdateIndexerSettings replaces Magpie's settings for one indexer and returns it.
func (r *AcquisitionRepository) UpdateIndexerSettings(ctx context.Context, prowlarrID int, s domain.IndexerSettings) (domain.Indexer, error) {
	err := r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).Indexers.Where(ant.Eq(&models.Indexers.ProwlarrID, prowlarrID)).Update(ctx,
			ant.Set(&models.Indexers.Priority, s.Priority),
			ant.Set(&models.Indexers.MinSeeders, s.MinSeeders),
			ant.Set(&models.Indexers.SeedingModeOverride, s.SeedingOverride),
			ant.Set(&models.Indexers.SeedRatio, s.SeedRatio),
			ant.Set(&models.Indexers.SeedDays, s.SeedDays),
		))
	})
	if err != nil {
		return domain.Indexer{}, err
	}
	return r.Indexer(ctx, prowlarrID)
}

func indexersFrom(rows []*models.IndexerRow, err error) ([]domain.Indexer, error) {
	if err != nil {
		return nil, err
	}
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

// ImportedTarget is what a source was imported as, or "" when it wasn't.
func (r *AcquisitionRepository) ImportedTarget(ctx context.Context, source domain.SourceKey, kind domain.ImportSourceKind) (string, error) {
	row, err := one(database.Tables(ctx, r.db).AcquisitionImportSources.
		Where(ant.Eq(&models.AcquisitionImportSources.SourceKey, source), ant.Eq(&models.AcquisitionImportSources.Kind, kind)).First(ctx))
	if errors.Is(err, apperr.ErrNotFound) {
		return "", nil
	}
	return row.TargetID, err
}

func (r *AcquisitionRepository) SaveImportSource(ctx context.Context, source domain.SourceKey, kind domain.ImportSourceKind, target string) error {
	row := models.AcquisitionImportSourceRow{SourceKey: source, Kind: kind, TargetID: target}
	return only(database.Tables(ctx, r.db).AcquisitionImportSources.Upsert(ctx, &row, ant.OnConflict(&models.AcquisitionImportSources.SourceKey)))
}
