package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

type blocklistID string

// InsertSearch records a started search; results stay in memory.
func (r *AcquisitionRepository) InsertSearch(ctx context.Context, s events.SearchStarted, at time.Time) error {
	episodes, err := json.Marshal(utils.NonNil(s.Episodes))
	if err != nil {
		return err
	}
	return database.Tables(ctx, r.db).Searches.Insert(ctx, &models.SearchRow{ID: s.Search, TitleID: s.Title, EpisodeIDs: string(episodes), Trigger: s.Trigger, StartedAt: at})
}

func (r *AcquisitionRepository) CompleteSearch(ctx context.Context, c events.SearchCompleted, at time.Time) error {
	return only(database.Tables(ctx, r.db).Searches.Where(ant.Eq(&models.Searches.ID, c.Search)).Update(ctx,
		ant.Set(&models.Searches.CompletedAt, &at),
		ant.Set(&models.Searches.Accepted, c.Accepted),
		ant.Set(&models.Searches.Total, c.Total),
	))
}

// ErrBlocklistEntryNotFound is an unknown blocklist entry ID.
var ErrBlocklistEntryNotFound = apperr.New(apperr.KindNotFound, "blocklist_entry_not_found", "No such blocklist entry")

// Blocklist lists a title's entries, or every entry for an empty title, newest first, expired
// temporary entries included.
func (r *AcquisitionRepository) Blocklist(ctx context.Context, title domain.TitleID) ([]domain.BlocklistEntry, error) {
	query := database.Tables(ctx, r.db).BlocklistEntries.OrderByDesc(&models.BlocklistEntries.At).ThenByDesc(&models.BlocklistEntries.ID)
	if title != "" {
		query = query.Where(ant.Eq(&models.BlocklistEntries.TitleID, title))
	}
	rows, err := query.All(ctx)
	if err != nil {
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
	if e.ID == "" {
		e.ID = string(domain.NewID[blocklistID]())
	}
	row := models.BlocklistRow{
		ID: e.ID, TitleID: e.Title, InfoHash: e.InfoHash, ReleaseName: e.ReleaseName,
		Indexer: e.Indexer, Reason: e.Reason, At: e.At, ExpiresAt: e.ExpiresAt,
	}
	return e, r.db.Write(ctx, func(ctx context.Context) error { return database.Tables(ctx, r.db).BlocklistEntries.Insert(ctx, &row) })
}

// IsBlocklisted reports whether the release of e has an entry already, for the same title and the same reason.
func (r *AcquisitionRepository) IsBlocklisted(ctx context.Context, e domain.BlocklistEntry) (bool, error) {
	return database.Tables(ctx, r.db).BlocklistEntries.Where(
		ant.Eq(&models.BlocklistEntries.TitleID, e.Title),
		ant.Eq(&models.BlocklistEntries.Reason, e.Reason),
		ant.Eq(&models.BlocklistEntries.InfoHash, e.InfoHash),
		ant.Eq(&models.BlocklistEntries.ReleaseName, e.ReleaseName),
		ant.Eq(&models.BlocklistEntries.Indexer, e.Indexer),
	).Exists(ctx)
}

// ClaimRegrab records the REGRAB of an issue and reports false when it already ran.
func (r *AcquisitionRepository) ClaimRegrab(ctx context.Context, issue domain.IssueID, at time.Time) (bool, error) {
	return database.Tables(ctx, r.db).IssueRegrabs.Upsert(ctx, &models.IssueRegrabRow{IssueID: issue, HandledAt: at}, ant.OnConflict(&models.IssueRegrabs.IssueID).DoNothing())
}

// RemoveFromBlocklist deletes an entry and returns it. ErrBlocklistEntryNotFound for an unknown ID.
func (r *AcquisitionRepository) RemoveFromBlocklist(ctx context.Context, id string) (domain.BlocklistEntry, error) {
	var removed domain.BlocklistEntry
	err := r.db.Write(ctx, func(ctx context.Context) error {
		rows, err := database.Tables(ctx, r.db).BlocklistEntries.Where(ant.Eq(&models.BlocklistEntries.ID, id)).DeleteReturning(ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrBlocklistEntryNotFound
		}
		removed = rows[0].Entry()
		return nil
	})
	return removed, err
}

// RecordIndexerAnswer applies one search answer to an indexer's health, as the sync does: a failure
// marks it failing with the error, a success clears that and moves last_ok_at. Gone indexers are left alone.
func (r *AcquisitionRepository) RecordIndexerAnswer(ctx context.Context, prowlarrID int, failure string, at time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		indexer := database.Tables(ctx, r.db).Indexers.Where(ant.Eq(&models.Indexers.ProwlarrID, prowlarrID), ant.Ne(&models.Indexers.Status, domain.IndexerGone))
		if failure == "" {
			return only(indexer.Update(ctx,
				ant.Set(&models.Indexers.Status, domain.IndexerOK),
				ant.Set(&models.Indexers.LastError, ""),
				ant.Set(&models.Indexers.FailingSince, nil),
				ant.Set(&models.Indexers.LastOKAt, &at),
			))
		}
		if _, err := indexer.Update(ctx, ant.Set(&models.Indexers.Status, domain.IndexerFailing), ant.Set(&models.Indexers.LastError, failure)); err != nil {
			return err
		}
		return only(indexer.Where(ant.IsNull(&models.Indexers.FailingSince)).Update(ctx, ant.Set(&models.Indexers.FailingSince, &at)))
	})
}
