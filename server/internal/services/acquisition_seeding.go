package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/owner"
	"magpie/internal/repositories"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

// Defaults and ranges from 12-settings › Downloads and › Schedules.
const (
	DefaultSeedRatio = 2.0
	DefaultSeedDays  = 14

	SeedingGoalCheckInterval = 5 * time.Minute

	hoursPerDay = 24
)

var ErrInvalidSeedingOptions = apperr.New(apperr.KindInvalid, "invalid_seeding_options", "the seeding options are not valid")

// SeedingGoal is when a seeding download has seeded enough: either the ratio or the days, whichever first.
type SeedingGoal struct {
	Ratio float64 `json:"ratio"`
	Days  int     `json:"days"`
}

// SeedingGoalKey is the global goal; an indexer's own ratio or days win over it.
var SeedingGoalKey = settings.NewKey(owner.Acquisition, "seedingGoal", SeedingGoal{Ratio: DefaultSeedRatio, Days: DefaultSeedDays})

func (g SeedingGoal) Validate() error {
	var errs []error
	if g.Ratio < 0 || g.Ratio > domain.MaxSeedRatio {
		errs = append(errs, fmt.Errorf("seed ratio must be 0-%d", domain.MaxSeedRatio))
	}
	if g.Days < 0 || g.Days > domain.MaxSeedDays {
		errs = append(errs, fmt.Errorf("seed days must be 0-%d", domain.MaxSeedDays))
	}
	return domain.Invalid(ErrInvalidSeedingOptions, errs)
}

// forIndexer takes the indexer's own ratio and days where it has them.
func (g SeedingGoal) forIndexer(s domain.IndexerSettings) SeedingGoal {
	if s.SeedRatio != nil {
		g.Ratio = *s.SeedRatio
	}
	if s.SeedDays != nil {
		g.Days = *s.SeedDays
	}
	return g
}

func (g SeedingGoal) metBy(t clients.Torrent) bool {
	return t.Ratio >= g.Ratio || t.SeedingTime >= time.Duration(g.Days)*hoursPerDay*time.Hour
}

// SeedingOptions are the global "after download" mode and seeding goal.
type SeedingOptions struct {
	Mode domain.SeedingMode
	Goal SeedingGoal
}

func (o SeedingOptions) Validate() error {
	if o.Mode != domain.SeedUntilGoals && o.Mode != domain.DontSeed {
		return ErrInvalidSeedingOptions.With("unknown seeding mode %q", o.Mode)
	}
	return o.Goal.Validate()
}

func (s *DownloadService) SeedingOptions(ctx context.Context) (SeedingOptions, error) {
	mode, err := SeedingModeKey.Get(ctx, s.settings)
	if err != nil {
		return SeedingOptions{}, err
	}
	goal, err := SeedingGoalKey.Get(ctx, s.settings)
	return SeedingOptions{Mode: mode, Goal: goal}, err
}

// SetDownloadSettings changes Settings → Downloads and the seeding options together.
func (s *DownloadService) SetDownloadSettings(ctx context.Context, o DownloadOptions, seeding SeedingOptions) (DownloadOptions, SeedingOptions, error) {
	if err := errors.Join(o.Validate(), seeding.Validate()); err != nil {
		return DownloadOptions{}, SeedingOptions{}, err
	}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		return errors.Join(DownloadOptionsKey.Set(ctx, s.settings, o), SeedingModeKey.Set(ctx, s.settings, seeding.Mode), SeedingGoalKey.Set(ctx, s.settings, seeding.Goal))
	})
	if err != nil {
		return DownloadOptions{}, SeedingOptions{}, err
	}
	saved, err := s.Options(ctx)
	if err != nil {
		return DownloadOptions{}, SeedingOptions{}, err
	}
	savedSeeding, err := s.SeedingOptions(ctx)
	return saved, savedSeeding, err
}

// importableStates are the downloads Library may still import.
var importableStates = []domain.DownloadState{domain.DownloadStateCompleted, domain.DownloadStateImportPendingUser}

// AwaitUser keeps a completed download, with its data, while its import waits for the user.
func (s *DownloadService) AwaitUser(ctx context.Context, id domain.DownloadID) error {
	_, err := repositories.MoveDownload(s.db.Conn(ctx), id, []domain.DownloadState{domain.DownloadStateCompleted}, map[string]any{"state": domain.DownloadStateImportPendingUser})
	return err
}

// MarkImported moves a completed or waiting download to IMPORTED, once however many files a pack had,
// and queues the removal of a don't-seed torrent. That is a job, because a call to qBittorrent can't run in the
// transaction of the import.
func (s *DownloadService) MarkImported(ctx context.Context, id domain.DownloadID) error {
	moved, err := repositories.MoveDownload(s.db.Conn(ctx), id, importableStates, map[string]any{"state": domain.DownloadStateImported})
	if err != nil || !moved {
		return err
	}
	var mode domain.SeedingMode
	if err := s.db.Conn(ctx).Model(&models.DownloadRow{}).Where("id = ?", id).Select("seeding_mode").Scan(&mode).Error; err != nil {
		return err
	}
	if mode != domain.DontSeed {
		return nil
	}
	return s.jobs.Enqueue(ctx, ReleaseImported{Download: id})
}

// ReleaseImported removes an imported torrent from qBittorrent once Library moved its videos.
func (s *DownloadService) ReleaseImported(ctx context.Context, job ReleaseImported) error {
	state, err := s.sync(ctx)
	if err != nil {
		return err
	}
	return s.retire(ctx, job.Download, state)
}

// retire removes an imported download from qBittorrent with its data and whatever else is left in its
// folder; it stays IMPORTED.
func (s *DownloadService) retire(ctx context.Context, id domain.DownloadID, state clients.SyncState) error {
	d, err := s.acquisition.Download(ctx, id)
	if errors.Is(err, repositories.ErrDownloadNotFound) {
		return nil
	}
	if err != nil || d.RemovedAt != nil || d.State != domain.DownloadStateImported {
		return err
	}
	if err := s.qbittorrent.Delete(ctx, true, d.QbitHash); ignoreGone(err) != nil {
		return err
	}
	if t, ok := state.Torrents[d.QbitHash]; ok {
		s.removeContent(ctx, d.ID, t.ContentPath)
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		moved, err := repositories.MoveDownload(s.db.Conn(ctx), id, []domain.DownloadState{domain.DownloadStateImported}, map[string]any{"removed_at": s.clock.Now().UTC()})
		if err != nil || !moved {
			return err
		}
		return s.events.Publish(ctx, events.DownloadRemoved{Download: d.ID, Title: d.Title})
	})
	s.forget(id)
	return err
}

// DropFailedImport deletes a download Library couldn't import with its data, blocklists the release and
// grabs the next cached one, or queues a fresh search. An imported or removed download is left alone.
func (s *DownloadService) DropFailedImport(ctx context.Context, job DropFailedImport) error {
	d, err := s.acquisition.Download(ctx, job.Download)
	if errors.Is(err, repositories.ErrDownloadNotFound) {
		return nil
	}
	if err != nil || d.RemovedAt != nil || !slices.Contains(droppable, d.State) {
		return err
	}
	cfg, err := s.grabSettings(ctx)
	if err != nil {
		return err
	}
	return s.drop(ctx, d, rejection{Reason: domain.RejectImportFailed, State: domain.DownloadStateImportFailed}, cfg)
}

// CheckSeedingGoals removes every imported, seeding download that reached its goal, with its data. The
// library keeps its hardlink or copy.
func (s *DownloadService) CheckSeedingGoals(ctx context.Context) error {
	downloads, err := s.acquisition.ActiveDownloadsRow(ctx)
	if err != nil {
		return err
	}
	seeding := slices.DeleteFunc(downloads, func(d domain.TrackedDownload) bool {
		return d.State != domain.DownloadStateImported || d.SeedingMode != domain.SeedUntilGoals
	})
	if len(seeding) == 0 {
		return nil
	}
	state, err := s.sync(ctx)
	if err != nil {
		return err
	}
	global, err := SeedingGoalKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range seeding {
		t, found := state.Torrents[d.QbitHash]
		if !found {
			continue
		}
		goal := global
		if ix, err := s.acquisition.Indexer(ctx, d.IndexerID); err == nil {
			goal = global.forIndexer(ix.Settings)
		}
		if goal.metBy(t) {
			errs = append(errs, s.retire(ctx, d.ID, state))
		}
	}
	return errors.Join(errs...)
}

var errOutsideSavePath = errors.New("acquisition: not strictly inside qBittorrent's save path")

// removeContent deletes what qBittorrent leaves of a torrent's folder or single file. It only logs a
// failure: the torrent is already gone from qBittorrent.
func (s *DownloadService) removeContent(ctx context.Context, id domain.DownloadID, contentPath string) {
	path, err := s.contentPath(ctx, contentPath)
	if err == nil {
		err = s.files.RemoveAll(path)
	}
	if err != nil {
		slog.ErrorContext(ctx, "acquisition: couldn't delete an imported download's folder", "download", id, "path", path, "error", err)
		return
	}
	slog.InfoContext(ctx, "acquisition: deleted an imported download's folder", "download", id, "path", path)
}

func (s *DownloadService) contentPath(ctx context.Context, reported string) (string, error) {
	root, err := s.location.SavePath(ctx)
	if err != nil {
		return "", err
	}
	path, err := s.location.LocalPath(ctx, reported)
	if err == nil && !insideSavePath(root, path) {
		err = errOutsideSavePath
	}
	return path, err
}

// insideSavePath refuses the save path itself and anything outside it.
func insideSavePath(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsAbs(root) && filepath.IsAbs(path) && rel != "." && filepath.IsLocal(rel)
}
