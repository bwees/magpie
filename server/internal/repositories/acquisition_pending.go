package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type pendingID string

func pendingFrom(rows []models.PendingRow) ([]domain.PendingRelease, error) {
	list := make([]domain.PendingRelease, 0, len(rows))
	for _, row := range rows {
		p, err := row.Pending()
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, nil
}

// PendingReleases lists a title's held releases, or every one for an empty title, oldest publish first.
func (r *AcquisitionRepository) PendingReleases(ctx context.Context, title domain.TitleID) ([]domain.PendingRelease, error) {
	return pendingReleases(r.DB.Conn(ctx), title)
}

func pendingReleases(conn *gorm.DB, title domain.TitleID) ([]domain.PendingRelease, error) {
	query := conn.Order("publish_at, id")
	if title != "" {
		query = query.Where("title_id = ?", title)
	}
	var rows []models.PendingRow
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	return pendingFrom(rows)
}

// HoldReleases stores releases for later; one already held for the title is kept as it is.
func HoldReleases(tx *gorm.DB, held []domain.PendingRelease) error {
	for _, p := range held {
		episodes, err := json.Marshal(utils.NonNil(p.Episodes))
		if err != nil {
			return err
		}
		release, err := json.Marshal(p.Release)
		if err != nil {
			return err
		}
		row := models.PendingRow{
			ID: string(domain.NewID[pendingID]()), TitleID: p.Title, EpisodeIDs: string(episodes),
			ReleaseKey: pendingKey(p.IndexerID, p.Release), IndexerID: p.IndexerID, Release: string(release),
			Trigger: p.Trigger, Reason: p.Reason, PublishAt: p.PublishAt, AddedAt: p.AddedAt,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func pendingKey(indexerID int, item domain.TorznabItem) string {
	return fmt.Sprintf("%d|%s", indexerID, domain.ReleaseGUID(item))
}

// DropPending deletes a title's held releases that cover any of items; a nil items drops them all.
func DropPending(tx *gorm.DB, title domain.TitleID, items ItemSet) error {
	held, err := pendingReleases(tx, title)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, p := range held {
		if items == nil || items.Overlaps(p.Episodes) {
			ids = append(ids, p.ID)
		}
	}
	return DeletePending(tx, ids)
}

func DeletePending(tx *gorm.DB, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return tx.Delete(&models.PendingRow{}, "id IN ?", ids).Error
}

// ClaimSearchKey records a search job about to be queued. It is false when one with the key is still queued.
func (r *AcquisitionRepository) ClaimSearchKey(ctx context.Context, key string, at time.Time) (bool, error) {
	result := r.DB.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&models.SearchJobRow{Key: key, QueuedAt: at})
	return result.RowsAffected > 0, result.Error
}

func (r *AcquisitionRepository) ReleaseSearchKey(ctx context.Context, key string) error {
	return r.DB.Write(ctx, func(ctx context.Context) error {
		return r.DB.Conn(ctx).Delete(&models.SearchJobRow{}, "key = ?", key).Error
	})
}

// ItemSet holds the items grabs or holds cover: episode IDs, or movieItem for a movie.
type ItemSet map[domain.EpisodeID]bool

// movieItem stands for a movie, which has no episodes.
const movieItem domain.EpisodeID = ""

func itemsOf(episodes []domain.EpisodeID) []domain.EpisodeID {
	if len(episodes) == 0 {
		return []domain.EpisodeID{movieItem}
	}
	return episodes
}

func (s ItemSet) Add(episodes []domain.EpisodeID) {
	for _, item := range itemsOf(episodes) {
		s[item] = true
	}
}

func (s ItemSet) Overlaps(episodes []domain.EpisodeID) bool {
	return slices.ContainsFunc(itemsOf(episodes), func(item domain.EpisodeID) bool { return s[item] })
}
