// Package database opens the SQLite writer and reader pools, migrates the file and takes backups.
package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path/filepath"
	"runtime"
	"time"

	"magpie/internal/config"
	"magpie/internal/database/models"

	"github.com/bwees/gusset"
	"github.com/ncruces/go-sqlite3"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
)

const (
	FileName = "magpie.db"

	driverName      = "sqlite3"
	fileScheme      = "file"
	dsnTxLock       = "_txlock"
	dsnPragma       = "_pragma"
	dsnMode         = "mode"
	modeReadOnly    = "ro"
	txLockImmediate = "immediate"

	readersPerProc     = 2
	slowQueryThreshold = 200 * time.Millisecond
)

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
	// tables is *models.Tables on the read-only pool. The compiler builds all methods of all ant tables again in each
	// package that knows this type, about 37,000 functions. So the type is hidden here, and Tables is not a method.
	tables any
	path   string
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
func New(writer *sql.DB, c config.Config) (*DB, error) {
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
	tables, err := ant.Wrap[models.Tables](sqlite.Dialect, reader, ant.WithLogger(slog.Default(), ant.SlowThreshold(slowQueryThreshold)))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open the tables: %w", err), reader.Close())
	}
	return &DB{writer: writer, reader: reader, tables: tables, path: path}, nil
}

// Open opens and migrates the database in a data dir without the application.
func Open(ctx context.Context, dataDir string) (*DB, error) {
	c := config.Config{DataDir: dataDir}
	writer, err := OpenWriter(c)
	if err != nil {
		return nil, err
	}
	d, err := New(writer, c)
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	if err := d.Migrate(ctx); err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

func (d *DB) Close() error { return errors.Join(d.reader.Close(), d.writer.Close()) }

// Tables returns the tables in the transaction of ctx, or on the read-only pool. Keep reads short and never hold
// one across network I/O.
func Tables(ctx context.Context, d *DB) *models.Tables {
	tables := d.tables.(*models.Tables)
	tx := gusset.CurrentTx(ctx)
	if tx == nil {
		return tables
	}
	joined, err := ant.UseTx(tables, tx)
	if err != nil {
		panic(fmt.Sprintf("database: join the transaction: %v", err)) // the tables of DB are valid for each transaction
	}
	return joined
}

// Write runs fn in a transaction. The ctx of fn carries the transaction, so every Tables that gets it reads and
// writes in the transaction. A Write inside a Write joins it. A Write that waits for its turn when ctx ends
// returns ctx's error.
func (d *DB) Write(ctx context.Context, fn func(ctx context.Context) error) error {
	return gusset.Tx(ctx, d.writer, fn)
}

// Path is the database file.
func (d *DB) Path() string { return d.path }

// SQLite's own lower() changes only ASCII letters. Searches lowercase their text in Go, so lower() must
// agree with Go for every letter.
func init() {
	sqlite3.AutoExtension(func(c *sqlite3.Conn) error {
		return c.CreateFunction("lower", 1, sqlite3.DETERMINISTIC|sqlite3.INNOCUOUS, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			ctx.ResultRawText(bytes.ToLower(arg[0].RawText()))
		})
	})
}

func writerDSN(path string) string {
	query := url.Values{}
	query.Set(dsnTxLock, txLockImmediate)
	for _, pragma := range writerPragmas {
		query.Add(dsnPragma, pragma)
	}
	return fileURL(path, query)
}

func readerDSN(path string) string {
	query := url.Values{}
	query.Set(dsnMode, modeReadOnly)
	for _, pragma := range readerPragmas {
		query.Add(dsnPragma, pragma)
	}
	return fileURL(path, query)
}

func fileURL(path string, query url.Values) string {
	return (&url.URL{Scheme: fileScheme, Path: path, RawQuery: query.Encode()}).String()
}
