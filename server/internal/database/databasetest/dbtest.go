// Package databasetest opens a migrated database in a test's temp dir.
package databasetest

import (
	"context"
	"testing"

	"magpie/internal/database"
)

// Open migrates a fresh database and closes it after the test.
func Open(t testing.TB) *database.DB {
	t.Helper()
	d, err := database.Open(context.Background(), t.TempDir(), database.Migrations()...)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}
