package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"

	"magpie/internal/database/legacy"
	"magpie/internal/database/migrations"
	"magpie/internal/database/models"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"
)

// baseline is the last migration that describes what a database of goose already has.
const baseline = "20261225223900"

var ErrSchemaAhead = errors.New("the database is from a newer version of Magpie")

// Migrate backs up a used database with pending migrations, and then runs them.
func (d *DB) Migrate(ctx context.Context) error {
	tables, err := ant.Wrap[models.Tables](sqlite.Dialect, d.writer)
	if err != nil {
		return err
	}
	fromGoose, err := legacy.Used(ctx, d.writer)
	if err != nil {
		return err
	}
	used, pending, err := status(ctx, tables)
	if err != nil {
		return err
	}
	if fromGoose || used && len(pending) > 0 {
		backup, err := d.Snapshot(ctx, BackupDir(filepath.Dir(d.path)), BackupKindPreMigration, time.Now())
		if err != nil {
			return fmt.Errorf("pre-migration backup: %w", err)
		}
		slog.InfoContext(ctx, "pre-migration backup taken", "backup", backup.Name)
	}
	if fromGoose {
		if err := d.leaveGoose(ctx); err != nil {
			return fmt.Errorf("move the database from goose to ant: %w", err)
		}
	}
	if err := migrate.Up(ctx, tables, migrations.Config()); err != nil {
		return fmt.Errorf("apply the migrations: %w", err)
	}
	for _, id := range pending {
		slog.InfoContext(ctx, "applied migration", "migration", id)
	}
	return nil
}

// status says if ant migrated the database before, and what it must apply now.
func status(ctx context.Context, tables *models.Tables) (used bool, pending []string, err error) {
	entries, err := migrate.Status(ctx, tables, migrations.Config())
	for _, entry := range entries {
		switch entry.State {
		case migrate.Pending:
			pending = append(pending, entry.ID)
		case migrate.Missing:
			return false, nil, fmt.Errorf("%w: this version does not know migration %s. Install the newer version, or restore a PRE_MIGRATION backup", ErrSchemaAhead, entry.ID)
		default:
			used = true
		}
	}
	return used, pending, err
}

// leaveGoose can start again after each step, because the last step removes the history of goose.
func (d *DB) leaveGoose(ctx context.Context) error {
	schema, err := migrations.Initial()
	if err != nil {
		return err
	}
	if err := legacy.Rebuild(ctx, d.writer, schema); err != nil {
		return err
	}
	config := migrations.Config()
	config.Out = io.Discard
	if err := migrate.Run[models.Tables](ctx, sqlite.Dialect, []string{"baseline", baseline, "--dsn", writerDSN(d.path)}, config); err != nil {
		return err
	}
	return legacy.Forget(ctx, d.writer)
}
