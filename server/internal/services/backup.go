package services

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"magpie/internal/database"
	"magpie/internal/owner"
	"magpie/internal/restart"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

const (
	timeOfDayLayout = "15:04"

	DefaultTime = "03:00"
	DefaultKeep = 7
	MinKeep     = 1
	MaxKeep     = 90
)

var ErrInvalidBackupSettings = errors.New("invalid backup settings")

type BackupSettings struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"`
	Keep    int    `json:"keep"`
}

var BackupSettingsKey = settings.NewKey(owner.Platform, "backups", BackupSettings{Enabled: true, Time: DefaultTime, Keep: DefaultKeep})

// Schedule checks the settings, and returns the times of the daily backup.
func (s BackupSettings) Schedule() (string, error) {
	if s.Keep < MinKeep || s.Keep > MaxKeep {
		return "", fmt.Errorf("%w: keep must be %d-%d", ErrInvalidBackupSettings, MinKeep, MaxKeep)
	}
	at, err := time.Parse(timeOfDayLayout, s.Time)
	if err != nil {
		return "", fmt.Errorf("%w: time must be HH:MM", ErrInvalidBackupSettings)
	}
	return fmt.Sprintf("%d %d * * *", at.Minute(), at.Hour()), nil
}

// DailyTimeout is enough for a large database on a slow disk.
const DailyTimeout = time.Hour

type BackupService struct {
	*Base
	restarter *restart.Restarter
	backupDir string
}

func NewBackupService(base *Base, r *restart.Restarter) *BackupService {
	return &BackupService{Base: base, restarter: r, backupDir: database.BackupDir(filepath.Dir(base.db.Path()))}
}

func (s *BackupService) RegisterHandlers(h *gusset.Handlers) {
	h.ScheduleFunc(s.times, s.Daily, gusset.HandlerOptions{Timeout: DailyTimeout})
}

func (s *BackupService) times(ctx context.Context) (string, error) {
	cfg, err := BackupSettingsKey.Get(ctx, s.settings)
	if err != nil || !cfg.Enabled {
		return "", err
	}
	return cfg.Schedule()
}

// Daily snapshots today's backup and deletes the oldest daily backups beyond the kept count.
func (s *BackupService) Daily(ctx context.Context) error {
	cfg, err := BackupSettingsKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	if _, err := s.db.Snapshot(ctx, s.backupDir, database.BackupKindDaily, s.clock.Now()); err != nil {
		return err
	}
	return database.PruneBackups(s.backupDir, database.BackupKindDaily, cfg.Keep)
}

// Manual snapshots the database now. The newest manual backups are kept, like pre-migration ones.
func (s *BackupService) Manual(ctx context.Context) (database.Backup, error) {
	return s.db.Snapshot(ctx, s.backupDir, database.BackupKindManual, s.clock.Now())
}

func (s *BackupService) List() ([]database.Backup, error) {
	return database.ListBackups(s.backupDir)
}

// Restore stages the named backup and restarts the server, which swaps it in when it starts again.
func (s *BackupService) Restore(name string) error {
	if err := database.StageRestore(s.db.Path(), s.backupDir, name); err != nil {
		return err
	}
	s.restarter.Restart()
	return nil
}
