package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
)

type blocklistID string

// InsertSearch records a started search; results stay in memory.
func InsertSearch(tx *gorm.DB, s events.SearchStarted, at time.Time) error {
	episodes, err := json.Marshal(utils.NonNil(s.Episodes))
	if err != nil {
		return err
	}
	return tx.Create(&models.SearchRow{ID: s.Search, TitleID: s.Title, EpisodeIDs: string(episodes), Trigger: s.Trigger, StartedAt: at}).Error
}

func CompleteSearch(tx *gorm.DB, c events.SearchCompleted, at time.Time) error {
	return tx.Model(&models.SearchRow{}).Where("id = ?", c.Search).Updates(map[string]any{
		"completed_at": at,
		"accepted":     c.Accepted,
		"total":        c.Total,
	}).Error
}

// SearchCompletedAt returns when a search completed, or nil while it runs. Returns api.ErrNotFound for an unknown search.
func (r *AcquisitionRepository) SearchCompletedAt(ctx context.Context, id domain.SearchID) (*time.Time, error) {
	var row models.SearchRow
	result := r.DB.Conn(ctx).Where("id = ?", id).Limit(1).Find(&row)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, apperr.ErrNotFound
	}
	return row.CompletedAt, nil
}

// ErrBlocklistEntryNotFound is an unknown blocklist entry ID.
var ErrBlocklistEntryNotFound = apperr.New(apperr.KindNotFound, "blocklist_entry_not_found", "No such blocklist entry")

// Blocklist lists a title's entries, or every entry for an empty title, newest first, expired
// temporary entries included.
func (r *AcquisitionRepository) Blocklist(ctx context.Context, title domain.TitleID) ([]domain.BlocklistEntry, error) {
	query := r.DB.Conn(ctx).Order("at DESC, id DESC")
	if title != "" {
		query = query.Where("title_id = ?", title)
	}
	var rows []models.BlocklistRow
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	entries := make([]domain.BlocklistEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, row.Entry())
	}
	return entries, nil
}

// AddToBlocklist stores an entry and returns it, with a new ID unless it has one.
func (r *AcquisitionRepository) AddToBlocklist(ctx context.Context, e domain.BlocklistEntry) (domain.BlocklistEntry, error) {
	err := r.DB.Write(ctx, func(ctx context.Context) error {
		var err error
		e, err = InsertBlocklistEntry(r.DB.Conn(ctx), e)
		return err
	})
	return e, err
}

func InsertBlocklistEntry(tx *gorm.DB, e domain.BlocklistEntry) (domain.BlocklistEntry, error) {
	if e.ID == "" {
		e.ID = string(domain.NewID[blocklistID]())
	}
	row := models.BlocklistRow{
		ID: e.ID, TitleID: e.Title, InfoHash: e.InfoHash, ReleaseName: e.ReleaseName,
		Indexer: e.Indexer, Reason: e.Reason, At: e.At, ExpiresAt: e.ExpiresAt,
	}
	return e, tx.Create(&row).Error
}

// RemoveFromBlocklist deletes an entry and returns it. ErrBlocklistEntryNotFound for an unknown ID.
func (r *AcquisitionRepository) RemoveFromBlocklist(ctx context.Context, id string) (domain.BlocklistEntry, error) {
	var removed domain.BlocklistEntry
	err := r.DB.Write(ctx, func(ctx context.Context) error {
		var rows []models.BlocklistRow
		if err := r.DB.Conn(ctx).Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrBlocklistEntryNotFound
		}
		removed = rows[0].Entry()
		return r.DB.Conn(ctx).Delete(&models.BlocklistRow{}, "id = ?", id).Error
	})
	return removed, err
}

// RecordIndexerAnswer applies one search answer to an indexer's health, as the sync does: a failure
// marks it failing with the error, a success clears that and moves last_ok_at. Gone indexers are left alone.
func (r *AcquisitionRepository) RecordIndexerAnswer(ctx context.Context, prowlarrID int, failure string, at time.Time) error {
	return r.DB.Write(ctx, func(ctx context.Context) error {
		query := r.DB.Conn(ctx).Model(&models.IndexerRow{}).Where("prowlarr_id = ? AND status <> ?", prowlarrID, domain.IndexerGone)
		if failure == "" {
			return query.Updates(map[string]any{"status": domain.IndexerOK, "last_error": "", "failing_since": nil, "last_ok_at": at}).Error
		}
		if err := query.Updates(map[string]any{"status": domain.IndexerFailing, "last_error": failure}).Error; err != nil {
			return err
		}
		return r.DB.Conn(ctx).Model(&models.IndexerRow{}).Where("prowlarr_id = ? AND failing_since IS NULL AND status = ?", prowlarrID, domain.IndexerFailing).
			Update("failing_since", at).Error
	})
}
