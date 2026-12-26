package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"github.com/skudra-go/ant"
)

type pendingID string

// PendingReleases lists a title's held releases, or every one for an empty title, oldest publish first.
func (r *AcquisitionRepository) PendingReleases(ctx context.Context, title domain.TitleID) ([]domain.PendingRelease, error) {
	query := database.Tables(ctx, r.db).PendingReleases.OrderBy(&models.PendingReleases.PublishAt).ThenBy(&models.PendingReleases.ID)
	if title != "" {
		query = query.Where(ant.Eq(&models.PendingReleases.TitleID, title))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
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

// HoldReleases stores releases for later; one already held for the title is kept as it is.
func (r *AcquisitionRepository) HoldReleases(ctx context.Context, held []domain.PendingRelease) error {
	oneForEachRelease := ant.OnConflict(&models.PendingReleases.TitleID).And(ant.F(&models.PendingReleases.ReleaseKey)).DoNothing()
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
		if _, err := database.Tables(ctx, r.db).PendingReleases.Upsert(ctx, &row, oneForEachRelease); err != nil {
			return err
		}
	}
	return nil
}

func pendingKey(indexerID int, item domain.TorznabItem) string {
	return fmt.Sprintf("%d|%s", indexerID, domain.ReleaseGUID(item))
}

// DropPending deletes a title's held releases that cover any of items; a nil items drops them all.
func (r *AcquisitionRepository) DropPending(ctx context.Context, title domain.TitleID, items ItemSet) error {
	held, err := r.PendingReleases(ctx, title)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, p := range held {
		if items == nil || items.Overlaps(p.Episodes) {
			ids = append(ids, p.ID)
		}
	}
	return r.DeletePending(ctx, ids)
}

func (r *AcquisitionRepository) DeletePending(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return only(database.Tables(ctx, r.db).PendingReleases.Where(ant.In(&models.PendingReleases.ID, ids...)).Delete(ctx))
}

// ClaimSearchKey records a search job about to be queued. It is false when one with the key is still queued.
func (r *AcquisitionRepository) ClaimSearchKey(ctx context.Context, key string, at time.Time) (bool, error) {
	return database.Tables(ctx, r.db).SearchJobs.Upsert(ctx, &models.SearchJobRow{Key: key, QueuedAt: at}, ant.OnConflict(&models.SearchJobs.Key).DoNothing())
}

func (r *AcquisitionRepository) ReleaseSearchKey(ctx context.Context, key string) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).SearchJobs.Where(ant.Eq(&models.SearchJobs.Key, key)).Delete(ctx))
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
