package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/utils"

	"github.com/bwees/gusset"
)

const (
	// missingGrace keeps a just-added torrent that qBittorrent doesn't list yet from counting as removed.
	missingGrace = time.Minute
	// MarkSaveInterval is how often a moving progress mark is stored. After a restart a download's stall or
	// metadata clock reads at most this much long.
	MarkSaveInterval = time.Minute
)

// downloadStep is what a check does for a download, given its torrent's state.
type downloadStep string

const (
	stepNone            downloadStep = ""
	stepGone            downloadStep = "GONE"
	stepMetadata        downloadStep = "METADATA"
	stepMetadataTimeout downloadStep = "METADATA_TIMEOUT"
	stepFailed          downloadStep = "FAILED"
	stepCompleted       downloadStep = "COMPLETED"
	stepStalled         downloadStep = "STALLED"
)

// PollTimes is the qBittorrent poll's pace: quick while anything downloads, slow when idle.
func (s *DownloadService) PollTimes(ctx context.Context) (string, error) {
	active, err := s.acquisition.HasActiveDownloads(ctx)
	if active {
		return every(domain.ActivePollInterval), err
	}
	return every(domain.IdlePollInterval), err
}

// Poll syncs with qBittorrent, emits DownloadProgressed for each download that changed, and queues a
// check job for each one that needs action. Torrents Magpie didn't grab are ignored.
func (s *DownloadService) Poll(ctx context.Context) error {
	downloads, err := s.acquisition.ActiveDownloadsRow(ctx)
	if err != nil || len(downloads) == 0 {
		return err
	}
	state, err := s.sync(ctx)
	if err != nil {
		return err
	}
	options, err := DownloadOptionsKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	if err := s.loadMarks(ctx, downloads); err != nil {
		return err
	}
	now := s.clock.Now()
	for _, d := range downloads {
		t, found := state.Torrents[d.QbitHash]
		if found {
			s.observe(ctx, d, t, now)
		}
		if s.nextStep(d, t, found, now, options) == stepNone {
			continue
		}
		if err := s.jobs.Enqueue(ctx, CheckDownload{Download: d.ID}, gusset.EnqueueOptions{Unique: true}); err != nil {
			return err
		}
	}
	return s.saveMarks(ctx)
}

// loadMarks reads the stored marks of fetching downloads the poll hasn't seen since the server started.
func (s *DownloadService) loadMarks(ctx context.Context, downloads []domain.TrackedDownload) error {
	s.mu.Lock()
	unseen := []domain.DownloadID{}
	for _, d := range downloads {
		if _, seen := s.marks[d.ID]; !seen && slices.Contains(domain.FetchingStates, d.State) {
			unseen = append(unseen, d.ID)
		}
	}
	s.mu.Unlock()
	if len(unseen) == 0 {
		return nil
	}
	stored, err := s.acquisition.DownloadMarks(ctx, unseen)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, mark := range stored {
		s.marks[id] = mark
		s.savedMarks[id] = mark
	}
	return nil
}

// saveMarks stores the marks that moved MarkSaveInterval or more since they were last stored.
func (s *DownloadService) saveMarks(ctx context.Context) error {
	s.mu.Lock()
	moved := map[domain.DownloadID]domain.ProgressMark{}
	for id, mark := range s.marks {
		if saved, ok := s.savedMarks[id]; !ok || mark.At.Sub(saved.At) >= MarkSaveInterval {
			moved[id] = mark
		}
	}
	s.mu.Unlock()
	if len(moved) == 0 {
		return nil
	}
	if err := s.acquisition.SaveDownloadMarks(ctx, moved); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, mark := range moved {
		if _, tracked := s.marks[id]; tracked {
			s.savedMarks[id] = mark
		}
	}
	return nil
}

func (s *DownloadService) sync(ctx context.Context) (clients.SyncState, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	state, err := s.qbittorrent.Sync(ctx, s.rid)
	if err != nil {
		return clients.SyncState{}, err
	}
	s.rid = state.RID
	return state, nil
}

func (s *DownloadService) observe(ctx context.Context, d domain.TrackedDownload, t clients.Torrent, now time.Time) {
	progress := events.DownloadProgressed{
		Download: d.ID, State: displayState(d, t), Progress: t.Progress, SpeedBps: t.DownloadBps, UploadBps: t.UploadBps,
		ETA: domain.Duration(t.ETA), Ratio: t.Ratio,
	}
	s.mu.Lock()
	if mark, seen := s.marks[d.ID]; slices.Contains(domain.FetchingStates, d.State) && restartsClock(mark, seen, t) {
		s.marks[d.ID] = domain.ProgressMark{Progress: max(t.Progress, mark.Progress), At: now}
	}
	last, seen := s.live[d.ID]
	s.live[d.ID] = progress
	s.mu.Unlock()
	if !seen || last != progress {
		emit(ctx, s.events, progress)
	}
}

// restartsClock is a download seen for the first time, moving forward, or waiting for qBittorrent to fetch it.
func restartsClock(mark domain.ProgressMark, seen bool, t clients.Torrent) bool {
	return !seen || t.Progress > mark.Progress || slices.Contains(domain.WaitingStatuses, t.Status)
}

// displayState is the state the Downloads tab shows, from the stored state and qBittorrent's.
func displayState(d domain.TrackedDownload, t clients.Torrent) domain.DownloadState {
	switch {
	case d.State == domain.DownloadStateAwaitingMetadata, d.State == domain.DownloadStateImportPendingUser:
		return d.State
	case slices.Contains(domain.FinishedStates, d.State) && slices.Contains(domain.SeedingStatuses, t.Status):
		return domain.DownloadStateSeeding
	case slices.Contains(domain.FinishedStates, d.State):
		return d.State
	case t.Status == domain.TorrentStalledDL:
		return domain.DownloadStateStalled
	}
	return domain.DownloadStateDownloading
}

func (s *DownloadService) nextStep(d domain.TrackedDownload, t clients.Torrent, found bool, now time.Time, o DownloadOptions) downloadStep {
	if !found {
		if now.Sub(d.GrabbedAt) > missingGrace {
			return stepGone
		}
		return stepNone
	}
	switch d.State {
	case domain.DownloadStateAwaitingMetadata:
		switch {
		case t.HasMetadata:
			return stepMetadata
		case s.idleFor(d.ID, now) > o.MetadataTimeout.Std():
			return stepMetadataTimeout
		}
	case domain.DownloadStateDownloading:
		switch {
		case slices.Contains(domain.FailedStatuses, t.Status):
			return stepFailed
		case t.Progress >= 1 && slices.Contains(domain.FinishedStatuses, t.Status):
			return stepCompleted
		case s.idleFor(d.ID, now) > o.StalledLimit.Std():
			return stepStalled
		}
	}
	return stepNone
}

// idleFor is how long a download has been fetched without moving forward.
func (s *DownloadService) idleFor(id domain.DownloadID, now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	mark, seen := s.marks[id]
	if !seen {
		return 0
	}
	return now.Sub(mark.At)
}

// forget drops what the poll tracked for a download that left qBittorrent.
func (s *DownloadService) forget(id domain.DownloadID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.live, id)
	delete(s.marks, id)
	delete(s.savedMarks, id)
}

// Check acts on one download: the metadata check, completion with its backstop, a failure, a timeout
// or a stall. It reads the state afresh, so a repeated check changes nothing.
func (s *DownloadService) Check(ctx context.Context, job CheckDownload) error {
	d, err := s.acquisition.Download(ctx, job.Download)
	if errors.Is(err, repositories.ErrDownloadNotFound) {
		return nil
	}
	if err != nil || d.RemovedAt != nil {
		return err
	}
	state, err := s.sync(ctx)
	if err != nil {
		return err
	}
	cfg, err := s.grabSettings(ctx)
	if err != nil {
		return err
	}
	t, found := state.Torrents[d.QbitHash]
	switch s.nextStep(d, t, found, s.clock.Now(), cfg.options) {
	case stepGone:
		return s.markRemoved(ctx, d)
	case stepMetadata:
		return s.checkMetadata(ctx, d, cfg)
	case stepMetadataTimeout:
		return s.drop(ctx, d, rejection{Reason: domain.RejectMetadataTimeout, Temporary: true}, cfg)
	case stepFailed:
		failure := fmt.Sprintf("qBittorrent reports %s", t.Status)
		return s.drop(ctx, d, rejection{Reason: domain.RejectDownloadFailed, Failure: failure}, cfg)
	case stepCompleted:
		return s.complete(ctx, d, t, cfg)
	case stepStalled:
		failure := fmt.Sprintf("No progress for over %s", cfg.options.StalledLimit.Std())
		return s.drop(ctx, d, rejection{Reason: domain.RejectStalled, Temporary: true, Failure: failure}, cfg)
	}
	return nil
}

// checkMetadata runs the blocked-file check on a magnet whose file list just arrived, then starts it.
func (s *DownloadService) checkMetadata(ctx context.Context, d domain.TrackedDownload, cfg grabSettings) error {
	files, err := s.qbittorrent.Files(ctx, d.QbitHash)
	if err != nil || len(files) == 0 {
		return ignoreGone(err)
	}
	if file, blocked := cfg.blocked.firstMatch(filePaths(files)); blocked {
		return s.drop(ctx, d, rejection{Reason: domain.RejectBlockedFile, BlockedFile: &file}, cfg)
	}
	if err := s.qbittorrent.Start(ctx, d.QbitHash); err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		_, err := repositories.MoveDownload(s.db.Conn(ctx), d.ID, []domain.DownloadState{domain.DownloadStateAwaitingMetadata}, map[string]any{"state": domain.DownloadStateDownloading})
		return err
	})
}

// complete re-checks the final file list and publishes DownloadCompleted once it passes.
func (s *DownloadService) complete(ctx context.Context, d domain.TrackedDownload, t clients.Torrent, cfg grabSettings) error {
	files, err := s.qbittorrent.Files(ctx, d.QbitHash)
	if err != nil {
		return ignoreGone(err)
	}
	wanted := slices.DeleteFunc(files, func(f clients.TorrentFile) bool { return f.Priority <= 0 })
	if file, blocked := cfg.blocked.firstMatch(filePaths(wanted)); blocked {
		return s.drop(ctx, d, rejection{Reason: domain.RejectBlockedFile, BlockedFile: &file}, cfg)
	}
	completed := events.DownloadCompleted{
		Download: d.ID, Title: d.Title, Episodes: utils.NonNil(d.Episodes), ContentPath: t.ContentPath,
		Files: make([]events.DownloadFile, 0, len(wanted)), ReleaseName: d.ReleaseName, InfoHash: d.InfoHash, Quality: d.Quality,
		CFScore: d.CFScore, SeedingMode: d.SeedingMode,
	}
	for _, f := range wanted {
		completed.Files = append(completed.Files, events.DownloadFile{Path: f.Path, Size: f.Size})
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		moved, err := repositories.MoveDownload(s.db.Conn(ctx), d.ID, []domain.DownloadState{domain.DownloadStateDownloading}, map[string]any{
			"state": domain.DownloadStateCompleted, "progress": t.Progress, "completed_at": s.clock.Now().UTC(),
		})
		if err != nil || !moved {
			return err
		}
		return s.events.Publish(ctx, completed)
	})
}

// drop deletes a rejected download with its data, blocklists it and grabs the next cached release.
func (s *DownloadService) drop(ctx context.Context, d domain.TrackedDownload, r rejection, cfg grabSettings) error {
	if err := s.qbittorrent.Delete(ctx, true, d.QbitHash); ignoreGone(err) != nil {
		return err
	}
	r.Title, r.Episodes, r.Release, r.InfoHash, r.Indexer, r.Download = d.Title, d.Episodes, d.ReleaseName, d.InfoHash, d.Indexer, &d
	defer s.lockTitle(d.Title)()
	out := grabOutcome{rejections: []rejection{r}}
	if d.Search != nil {
		out.search, _ = s.searches.Find(*d.Search)
	}
	s.fallback(ctx, &out, cfg)
	return s.commit(ctx, out)
}

// markRemoved records a download that left qBittorrent, removed by the user here or in qBittorrent.
func (s *DownloadService) markRemoved(ctx context.Context, d domain.TrackedDownload) error {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		result := s.db.Conn(ctx).Model(&models.DownloadRow{}).Where("id = ? AND removed_at IS NULL", d.ID).
			Updates(map[string]any{"state": domain.DownloadStateRemoved, "removed_at": s.clock.Now().UTC()})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return s.events.Publish(ctx, events.DownloadRemoved{Download: d.ID, Title: d.Title})
	})
	s.forget(d.ID)
	return err
}

func filePaths(files []clients.TorrentFile) []string {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return paths
}

func ignoreGone(err error) error {
	if errors.Is(err, clients.ErrTorrentNotFound) {
		return nil
	}
	return err
}
