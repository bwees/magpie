// Package backup takes the daily database snapshot and lists and restores backups for admins.
package backup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"magpie/internal/platform/db"
	"magpie/internal/platform/owner"
	"magpie/internal/platform/restart"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

const (
	timeOfDayLayout = "15:04"

	DefaultTime = "03:00"
	DefaultKeep = 7
	MinKeep     = 1
	MaxKeep     = 90
)

var ErrInvalidSettings = errors.New("invalid backup settings")

type Settings struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"`
	Keep    int    `json:"keep"`
}

var SettingsKey = settings.NewKey(owner.Platform, "backups", Settings{Enabled: true, Time: DefaultTime, Keep: DefaultKeep})

// schedule checks the settings, and returns the times of the daily backup.
func (s Settings) schedule() (string, error) {
	if s.Keep < MinKeep || s.Keep > MaxKeep {
		return "", fmt.Errorf("%w: keep must be %d-%d", ErrInvalidSettings, MinKeep, MaxKeep)
	}
	at, err := time.Parse(timeOfDayLayout, s.Time)
	if err != nil {
		return "", fmt.Errorf("%w: time must be HH:MM", ErrInvalidSettings)
	}
	return fmt.Sprintf("%d %d * * *", at.Minute(), at.Hour()), nil
}

// dailyTimeout is enough for a large database on a slow disk.
const dailyTimeout = time.Hour

type Service struct {
	db        *db.DB
	store     *settings.Store
	clock     *gusset.Clock
	restarter *restart.Restarter
	backupDir string
}

func NewService(d *db.DB, store *settings.Store, clock *gusset.Clock, r *restart.Restarter) *Service {
	return &Service{db: d, store: store, clock: clock, restarter: r, backupDir: db.BackupDir(filepath.Dir(d.Path()))}
}

func (s *Service) RegisterHandlers(h *gusset.Handlers) {
	h.ScheduleFunc(s.times, s.Daily, gusset.HandlerOptions{Timeout: dailyTimeout})
}

func (s *Service) times(ctx context.Context) (string, error) {
	cfg, err := SettingsKey.Get(ctx, s.store)
	if err != nil || !cfg.Enabled {
		return "", err
	}
	return cfg.schedule()
}

// Daily snapshots today's backup and deletes the oldest daily backups beyond the kept count.
func (s *Service) Daily(ctx context.Context) error {
	cfg, err := SettingsKey.Get(ctx, s.store)
	if err != nil {
		return err
	}
	if _, err := s.db.Snapshot(ctx, s.backupDir, db.BackupKindDaily, s.clock.Now()); err != nil {
		return err
	}
	return db.PruneBackups(s.backupDir, db.BackupKindDaily, cfg.Keep)
}

// Manual snapshots the database now. The newest manual backups are kept, like pre-migration ones.
func (s *Service) Manual(ctx context.Context) (db.Backup, error) {
	return s.db.Snapshot(ctx, s.backupDir, db.BackupKindManual, s.clock.Now())
}

func (s *Service) List() ([]db.Backup, error) {
	return db.ListBackups(s.backupDir)
}

// Restore stages the named backup and restarts the server, which swaps it in when it starts again.
func (s *Service) Restore(name string) error {
	if err := db.StageRestore(s.db.Path(), s.backupDir, name); err != nil {
		return err
	}
	s.restarter.Restart()
	return nil
}
