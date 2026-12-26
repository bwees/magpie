package services

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Regrab answers an issue's REGRAB: it blocklists the release of the reported file for good, even a
// transcoded one, and queues a REGRAB search for the episode or the movie.
func (s *SearchService) Regrab(ctx context.Context, e events.IssueActionRequested) error {
	if e.Action != events.IssueActionRegrab {
		return nil
	}
	first, err := claimRegrab(s.db.Conn(ctx), e.Issue, s.clock.Now().UTC())
	if err != nil || !first {
		return err
	}
	files, err := s.reportedFiles(ctx, e)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := s.blocklistReported(ctx, f); err != nil {
			return err
		}
	}
	request := domain.SearchRequest{Title: e.Title, Episodes: []domain.EpisodeID{}, Trigger: domain.TriggerRegrab, Removed: e.RemovedDownloads}
	if e.Episode != nil {
		request.Episodes = append(request.Episodes, *e.Episode)
	}
	return s.queue.Add(ctx, request, 0)
}

// reportedFiles is the file covering the issue's episode, else every file of the title.
func (s *SearchService) reportedFiles(ctx context.Context, e events.IssueActionRequested) ([]domain.MediaFile, error) {
	if e.Episode == nil {
		return s.library.FilesForTitle(ctx, e.Title)
	}
	f, err := s.library.FileForEpisode(ctx, *e.Episode)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	return []domain.MediaFile{f}, err
}

// blocklistReported blocks the file's source torrent by hash, and by release name and indexer when its
// download is known, so an indexer that reports no hash can't offer it again. A scanned file with
// neither is only searched again.
func (s *SearchService) blocklistReported(ctx context.Context, f domain.MediaFile) error {
	indexer, err := sourceIndexer(s.db.Conn(ctx), f.Download)
	if err != nil {
		return err
	}
	entry := domain.BlocklistEntry{Title: f.Title, InfoHash: f.InfoHash, ReleaseName: f.ReleaseName, Indexer: indexer, Reason: domain.BlocklistIssue, At: s.clock.Now().UTC()}
	if entry.InfoHash == "" && (indexer == "" || entry.ReleaseName == "") {
		return nil
	}
	blocked, err := issueBlocked(s.db.Conn(ctx), entry)
	if err != nil || blocked {
		return err
	}
	_, err = repositories.InsertBlocklistEntry(s.db.Conn(ctx), entry)
	return err
}

// sourceIndexer is the indexer of the download a file came from; "" when unknown.
func sourceIndexer(tx *gorm.DB, id *domain.DownloadID) (string, error) {
	if id == nil {
		return "", nil
	}
	var names []string
	err := tx.Model(&models.DownloadRow{}).Where("id = ?", *id).Limit(1).Pluck("indexer", &names).Error
	if err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}

// claimRegrab records the issue's REGRAB and reports false when it already ran.
func claimRegrab(tx *gorm.DB, issue domain.IssueID, at time.Time) (bool, error) {
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.IssueRegrabRow{IssueID: issue, HandledAt: at})
	return result.RowsAffected > 0, result.Error
}

// issueBlocked reports whether the release already has an ISSUE entry, so a second REGRAB adds none.
func issueBlocked(tx *gorm.DB, e domain.BlocklistEntry) (bool, error) {
	var found int64
	err := tx.Model(&models.BlocklistRow{}).
		Where("title_id = ? AND reason = ? AND info_hash = ? AND release_name = ? AND indexer = ?", e.Title, e.Reason, e.InfoHash, e.ReleaseName, e.Indexer).
		Count(&found).Error
	return found > 0, err
}
