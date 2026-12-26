// Package legacy moves a database that goose migrated to the first migration of ant. The next version of Magpie does
// not have it: an older database must start this version one time.
package legacy

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pressly/goose/v3"
)

const (
	historySuffix = "_goose_db_version"
	oldPrefix     = "old_"
)

// Owners had one history each, and they ran in this order.
var Owners = []string{"platform", "identity", "catalog", "requests", "library", "acquisition", "subtitles", "transcode", "activity"}

//go:embed platform identity catalog requests library acquisition subtitles transcode activity
var files embed.FS

// Used says if goose migrated the database.
func Used(ctx context.Context, writer *sql.DB) (used bool, err error) {
	err = writer.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name LIKE '%"+historySuffix+"')").Scan(&used)
	return used, err
}

// Rebuild applies the last migrations of goose. Then it makes each table again as in schema, because ant names each
// constraint, has no defaults, and writes a time with its offset.
func Rebuild(ctx context.Context, writer *sql.DB, schema string) error {
	for _, owner := range Owners {
		if err := UpTo(ctx, writer, owner, goose.MaxVersion); err != nil {
			return fmt.Errorf("%s: %w", owner, err)
		}
	}

	conn, err := writer.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// SQLite ignores this inside a transaction. With foreign keys, DROP TABLE deletes the rows that point to the table.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := rebuild(ctx, tx, schema); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	return err
}

// UpTo applies the migrations of one owner, through version.
func UpTo(ctx context.Context, writer *sql.DB, owner string, version int64) error {
	dir, err := fs.Sub(files, owner)
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, writer, dir,
		goose.WithTableName(owner+historySuffix), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}
	_, err = provider.UpTo(ctx, version)
	return err
}

var newTable = regexp.MustCompile(`(?m)^CREATE TABLE "(\w+)"`)

func rebuild(ctx context.Context, tx *sql.Tx, schema string) error {
	tables := newTable.FindAllStringSubmatch(schema, -1)
	for _, table := range tables {
		indexes, err := names(ctx, tx, "SELECT name FROM sqlite_schema WHERE type = 'index' AND sql IS NOT NULL AND tbl_name = ?", table[1])
		if err != nil {
			return err
		}
		for _, index := range indexes {
			if _, err := tx.ExecContext(ctx, "DROP INDEX "+index); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table[1]+" RENAME TO "+oldPrefix+table[1]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	for _, table := range tables {
		if err := move(ctx, tx, table[1]); err != nil {
			return fmt.Errorf("move the rows of %s: %w", table[1], err)
		}
	}
	broken, err := names(ctx, tx, `SELECT "table" FROM pragma_foreign_key_check`)
	if err == nil && len(broken) > 0 {
		err = fmt.Errorf("rows of %s point to a row that does not exist", strings.Join(broken, ", "))
	}
	return err
}

// valueOf is how a column of the old table goes to the new one. ant writes a time with its offset and without zeros at
// the end of the fraction, and times compare as text.
const valueOf = `SELECT CASE upper(type) WHEN 'DATETIME'
	THEN 'rtrim(rtrim(strftime(''%Y-%m-%d %H:%M:%f'', ' || name || '), ''0''), ''.'') || ''+00:00'''
	ELSE name END FROM pragma_table_info(?)`

// move copies the columns that the new table has, and drops the old table.
func move(ctx context.Context, tx *sql.Tx, table string) error {
	columns, err := names(ctx, tx, "SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return err
	}
	values, err := names(ctx, tx, valueOf, table)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s; DROP TABLE %s",
		table, strings.Join(columns, ", "), strings.Join(values, ", "), oldPrefix+table, oldPrefix+table))
	return err
}

func names(ctx context.Context, tx *sql.Tx, query string, args ...any) (found []string, err error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Err(), rows.Close()) }()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		found = append(found, name)
	}
	return found, nil
}

// Forget drops the history of goose.
func Forget(ctx context.Context, writer *sql.DB) error {
	for _, owner := range Owners {
		if _, err := writer.ExecContext(ctx, "DROP TABLE IF EXISTS "+owner+historySuffix); err != nil {
			return err
		}
	}
	return nil
}
