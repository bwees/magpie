package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// Regrab answers an issue's REGRAB: it blocklists the release of the reported file for good, even a
// transcoded one, and queues a REGRAB search for the episode or the movie.
func (s *SearchService) Regrab(ctx context.Context, e events.IssueActionRequested) error {
	if e.Action != events.IssueActionRegrab {
		return nil
	}
	first, err := s.acquisition.ClaimRegrab(ctx, e.Issue, s.clock.Now().UTC())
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
	indexer, err := s.sourceIndexer(ctx, f.Download)
	if err != nil {
		return err
	}
	entry := domain.BlocklistEntry{Title: f.Title, InfoHash: f.InfoHash, ReleaseName: f.ReleaseName, Indexer: indexer, Reason: domain.BlocklistIssue, At: s.clock.Now().UTC()}
	if entry.InfoHash == "" && (indexer == "" || entry.ReleaseName == "") {
		return nil
	}
	blocked, err := s.acquisition.IsBlocklisted(ctx, entry)
	if err != nil || blocked {
		return err
	}
	_, err = s.acquisition.AddToBlocklist(ctx, entry)
	return err
}

// sourceIndexer is the indexer of the download a file came from; "" when unknown.
func (s *SearchService) sourceIndexer(ctx context.Context, id *domain.DownloadID) (string, error) {
	if id == nil {
		return "", nil
	}
	d, err := s.acquisition.Download(ctx, *id)
	if errors.Is(err, repositories.ErrDownloadNotFound) {
		return "", nil
	}
	return d.Indexer, err
}
