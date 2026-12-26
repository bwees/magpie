// Package legacytest makes databases of older versions of Magpie.
package legacytest

import (
	"database/sql"
	"path/filepath"
	"testing"

	"magpie/internal/database/legacy"

	_ "github.com/ncruces/go-sqlite3/driver"
)

// release013 has the last migration of each owner in version 0.13.0, the last version before gusset.
var release013 = map[string]int64{
	"platform": 4, "identity": 3, "catalog": 4, "requests": 3, "library": 6, "acquisition": 9, "subtitles": 3, "transcode": 4, "activity": 8,
}

// Release013 makes the database of version 0.13.0 in the data dir. The caller closes the pool.
func Release013(t testing.TB, dir string) *sql.DB {
	t.Helper()
	pool, err := sql.Open("sqlite3", "file:"+filepath.Join(dir, "magpie.db")+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	for _, owner := range legacy.Owners {
		if err := legacy.UpTo(t.Context(), pool, owner, release013[owner]); err != nil {
			t.Fatalf("%s: %v", owner, err)
		}
	}
	return pool
}
