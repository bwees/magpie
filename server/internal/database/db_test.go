package database

import (
	"context"
	"errors"
	"fmt"
	"magpie/internal/database/models"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const parallelWriters = 50

type testDB struct {
	dir       string
	path      string
	backupDir string
}

func newTestDB(t *testing.T) testDB {
	t.Helper()
	dir := t.TempDir()
	return testDB{dir: dir, path: filepath.Join(dir, FileName), backupDir: BackupDir(dir)}
}

func (td testDB) open(t *testing.T) *DB {
	t.Helper()
	d, err := Open(context.Background(), td.dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func insertSetting(ctx context.Context, d *DB, key string) error {
	return Tables(ctx, d).Settings.Insert(ctx, &models.SettingRow{Key: key, Value: "1", UpdatedAt: time.Now()})
}

func backupsOfKind(t *testing.T, dir string, kind BackupKind) []Backup {
	t.Helper()
	all, err := ListBackups(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found []Backup
	for _, b := range all {
		if b.Kind == kind {
			found = append(found, b)
		}
	}
	return found
}

func TestOpenIsIdempotent(t *testing.T) {
	td := newTestDB(t)
	for range 2 {
		if err := td.open(t).Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
	}
}

func TestWriterPoolSettings(t *testing.T) {
	d := newTestDB(t).open(t)

	pragmas := map[string]string{
		"journal_mode": "wal",
		"synchronous":  "1",
		"foreign_keys": "1",
	}
	for pragma, want := range pragmas {
		var got string
		if err := d.writer.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil {
			t.Fatalf("pragma %s: %v", pragma, err)
		}
		if !strings.EqualFold(got, want) {
			t.Errorf("pragma %s = %q, want %q", pragma, got, want)
		}
	}

	if got := d.writer.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("writer max open connections = %d, want 1", got)
	}
	if !strings.Contains(writerDSN(d.Path()), dsnTxLock+"="+txLockImmediate) {
		t.Errorf("writer DSN lacks %s=%s", dsnTxLock, txLockImmediate)
	}
}

func TestReaderPoolIsReadOnly(t *testing.T) {
	d := newTestDB(t).open(t)

	if err := insertSetting(t.Context(), d, "platform.x"); err == nil {
		t.Fatal("reader pool accepted a write")
	}
}

func TestParallelWritersNeverSeeLockedDatabase(t *testing.T) {
	d := newTestDB(t).open(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, parallelWriters*2)
	for i := range parallelWriters {
		wg.Go(func() {
			errs <- d.Write(ctx, func(ctx context.Context) error {
				return insertSetting(ctx, d, fmt.Sprintf("platform.test.%d", i))
			})
		})
		wg.Go(func() {
			_, err := Tables(ctx, d).Settings.Count(ctx)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("concurrent access failed: %v", err)
		}
	}
	count, err := Tables(ctx, d).Settings.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != parallelWriters {
		t.Errorf("rows = %d, want %d", count, parallelWriters)
	}
}

func TestAWriteInsideAWriteJoinsIt(t *testing.T) {
	d := newTestDB(t).open(t)
	count := func(ctx context.Context) int64 {
		n, err := Tables(ctx, d).Settings.Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	errRollback := errors.New("rollback")

	err := d.Write(t.Context(), func(ctx context.Context) error {
		if err := d.Write(ctx, func(ctx context.Context) error { return insertSetting(ctx, d, "platform.x") }); err != nil {
			return err
		}
		if inside, outside := count(ctx), count(t.Context()); inside != 1 || outside != 0 {
			t.Errorf("rows in the transaction = %d, outside = %d, want 1 and 0", inside, outside)
		}
		return errRollback
	})

	if !errors.Is(err, errRollback) {
		t.Fatalf("err = %v, want rollback", err)
	}
	if n := count(t.Context()); n != 0 {
		t.Errorf("rows after the rollback = %d, want 0", n)
	}
}

func TestFreshDatabaseSkipsPreMigrationBackup(t *testing.T) {
	td := newTestDB(t)
	td.open(t)

	if got := backupsOfKind(t, td.backupDir, BackupKindPreMigration); len(got) != 0 {
		t.Errorf("fresh database took %d pre-migration backups", len(got))
	}
}
