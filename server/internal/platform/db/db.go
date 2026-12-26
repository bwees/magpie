// Package db opens the SQLite writer and reader pools, runs each owner's goose migrations and takes backups.
package db

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"magpie/internal/platform/config"

	"github.com/bwees/gusset"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const (
	FileName = "magpie.db"

	driverName      = "sqlite3"
	fileScheme      = "file"
	dsnTxLock       = "_txlock"
	dsnTimeFormat   = "_timefmt"
	dsnPragma       = "_pragma"
	dsnMode         = "mode"
	modeReadOnly    = "ro"
	txLockImmediate = "immediate"

	readersPerProc     = 2
	slowQueryThreshold = 200 * time.Millisecond
)

// SQLite's own UTC format with fixed-width milliseconds sorts the same as text and as time, so range
// queries on time columns work, and it still reads CURRENT_TIMESTAMP values.
const timeFormat = sqlite3.TimeFormat4

var writerPragmas = []string{
	"journal_mode(WAL)",
	"synchronous(NORMAL)",
	"foreign_keys(ON)",
	"busy_timeout(5000)",
}

var readerPragmas = []string{
	"busy_timeout(5000)",
}

// DB is the single writer connection plus a read-only pool. Every write goes through Write.
type DB struct {
	writer, reader *sql.DB
	// orm opens the file on its first use, because a command such as openapi has no file. It is on the read-only
	// pool: GORM sends a query when it opens, and a transaction can hold the one writer connection then.
	orm        func() *gorm.DB
	path       string
	migrations []MigrationSet
}

// OpenWriter returns the one connection that writes. gusset runs its transactions and its jobs on it.
func OpenWriter(c config.Config) (*sql.DB, error) {
	dir, err := c.PrepareDataDir()
	if err != nil {
		return nil, err
	}
	writer, err := sql.Open(driverName, writerDSN(filepath.Join(dir, FileName)))
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	return writer, nil
}

// New adds the read-only pool to the writer.
func New(writer *sql.DB, c config.Config, migrations []MigrationSet) (*DB, error) {
	dir, err := filepath.Abs(c.DataDir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, FileName)
	reader, err := sql.Open(driverName, readerDSN(path))
	if err != nil {
		return nil, err
	}
	reader.SetMaxOpenConns(runtime.GOMAXPROCS(0) * readersPerProc)
	return &DB{writer: writer, reader: reader, orm: lazyGorm(reader), path: path, migrations: migrations}, nil
}

// Open opens and migrates the database in a data dir without the application.
func Open(ctx context.Context, dataDir string, migrations ...MigrationSet) (*DB, error) {
	c := config.Config{DataDir: dataDir}
	writer, err := OpenWriter(c)
	if err != nil {
		return nil, err
	}
	d, err := New(writer, c, migrations)
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	if err := d.Migrate(ctx); err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

func (d *DB) Close() error { return errors.Join(d.reader.Close(), d.writer.Close()) }

// Conn returns the transaction in ctx, or the read-only pool. Keep reads short and never hold one across
// network I/O.
func (d *DB) Conn(ctx context.Context) *gorm.DB {
	conn := d.orm().WithContext(ctx)
	if tx := gusset.CurrentTx(ctx); tx != nil {
		conn.Statement.ConnPool = tx
	}
	return conn
}

// Write runs fn in a transaction. The ctx of fn carries the transaction, so every Conn that gets it reads and
// writes in the transaction. A Write inside a Write joins it. A Write that waits for its turn when ctx ends
// returns ctx's error.
func (d *DB) Write(ctx context.Context, fn func(ctx context.Context) error) error {
	return gusset.Tx(ctx, d.writer, fn)
}

// Path is the database file.
func (d *DB) Path() string { return d.path }

var gormLogger = logger.New(log.Default(), logger.Config{
	SlowThreshold:             slowQueryThreshold,
	LogLevel:                  logger.Warn,
	IgnoreRecordNotFoundError: true,
})

// SQLite's own lower() changes only ASCII letters. Searches lowercase their text in Go, so lower() must
// agree with Go for every letter.
func init() {
	sqlite3.AutoExtension(func(c *sqlite3.Conn) error {
		return c.CreateFunction("lower", 1, sqlite3.DETERMINISTIC|sqlite3.INNOCUOUS, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			ctx.ResultRawText(bytes.ToLower(arg[0].RawText()))
		})
	})
}

func lazyGorm(pool *sql.DB) func() *gorm.DB {
	return sync.OnceValue(func() *gorm.DB {
		orm, err := gorm.Open(gormlite.OpenDB(pool), &gorm.Config{Logger: gormLogger, SkipDefaultTransaction: true})
		if err != nil {
			// GORM returns no statement with an error, and each query needs one to report the error.
			orm.Statement = &gorm.Statement{DB: orm, ConnPool: pool, Clauses: map[string]clause.Clause{}}
			_ = orm.AddError(fmt.Errorf("open the database: %w", err))
		}
		return orm
	})
}

func writerDSN(path string) string {
	query := url.Values{}
	query.Set(dsnTxLock, txLockImmediate)
	query.Set(dsnTimeFormat, string(timeFormat))
	for _, pragma := range writerPragmas {
		query.Add(dsnPragma, pragma)
	}
	return fileURL(path, query)
}

func readerDSN(path string) string {
	query := url.Values{}
	query.Set(dsnMode, modeReadOnly)
	query.Set(dsnTimeFormat, string(timeFormat))
	for _, pragma := range readerPragmas {
		query.Add(dsnPragma, pragma)
	}
	return fileURL(path, query)
}

func fileURL(path string, query url.Values) string {
	return (&url.URL{Scheme: fileScheme, Path: path, RawQuery: query.Encode()}).String()
}
