package database

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/legacy/legacytest"
	"magpie/internal/database/models"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/schema"
)

func TestANewDatabaseHasTheSchemaOfTheModels(t *testing.T) {
	assertSchema(t, newTestDB(t).open(t))
}

func TestADatabaseOfGooseMovesToAntOnce(t *testing.T) {
	td := newTestDB(t)
	old := legacytest.Release013(t, td.dir)
	if _, err := old.Exec(rowsOfRelease013); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		d := td.open(t)
		assertSchema(t, d)
		assertMovedRows(t, d)
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if got := backupsOfKind(t, td.backupDir, BackupKindPreMigration); len(got) != 1 {
		t.Errorf("pre-migration backups = %d, want 1", len(got))
	}
}

func TestADatabaseOfANewerVersionDoesNotStart(t *testing.T) {
	td := newTestDB(t)
	d := td.open(t)
	_, err := d.writer.Exec("INSERT INTO ant_migrations SELECT kind, '29990101000000', 'future', checksum, applied_at, duration_ms, success, error FROM ant_migrations LIMIT 1")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), td.dir); !errors.Is(err, ErrSchemaAhead) {
		t.Errorf("open = %v, want ErrSchemaAhead", err)
	}
}

const rowsOfRelease013 = `
INSERT INTO catalog_titles (id, kind, tmdb_id, name, origin, added_at, metadata_refreshed_at, released_at)
	VALUES ('t1', 'SERIES', 7, 'Bluey', 'REQUEST', '2026-01-02 03:04:05.120', '2026-01-02 03:04:00.000', NULL);
INSERT INTO catalog_episodes (id, title_id, tmdb_episode_id, season_number, episode_number, aired_season, aired_number)
	VALUES ('e1', 't1', 70, 1, 1, 1, 1);
INSERT INTO library_root_folders VALUES ('r1', 'SERIES', '/tv', 1, '2026-01-01 00:00:00.000');
INSERT INTO library_media_files (id, title_id, root_folder_id, path, size, quality, release_name, os_hash, media_info, etag, origin, imported_at)
	VALUES ('f1', 't1', 'r1', '/tv/a.mkv', 5, '{}', '', '', '{}', '', 'REQUEST', '2026-01-03 00:00:00.500');
INSERT INTO library_media_file_episodes VALUES ('f1', 'e1', 1, 1);
INSERT INTO requests_requests (id, user_id, kind, tmdb_id, scope, seasons, profile_id, status, created_at)
	VALUES ('q1', 'u1', 'SERIES', 7, 'SEASONS', '[1,2]', 'p1', 'PENDING', '2026-01-01 00:00:00.000');
INSERT INTO requests_request_items VALUES ('q1', 'e1', NULL);`

func assertMovedRows(t *testing.T, d *DB) {
	t.Helper()
	ctx := t.Context()
	title, err := Tables(ctx, d).Titles.Find(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 2, 3, 4, 5, 120e6, time.UTC); !title.AddedAt.Equal(want) || title.ReleasedAt != nil || title.Aliases != "[]" {
		t.Errorf("title = %+v, want added at %v", title, want)
	}
	// Both times have the same second, so the text must sort as the time does.
	added := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	if n, err := Tables(ctx, d).Titles.Where(ant.Lte(&models.Titles.MetadataRefreshedAt, added)).Count(ctx); err != nil || n != 1 {
		t.Errorf("titles refreshed until %v = %d, %v; want 1", added, n, err)
	}
	request, err := Tables(ctx, d).Requests.Find(ctx, "q1")
	if err != nil || !slices.Equal(request.Seasons.V, []int{1, 2}) {
		t.Errorf("request = %+v, %v", request, err)
	}
	for name, table := range map[string]interface {
		Count(context.Context) (int64, error)
	}{
		"episodes": &Tables(ctx, d).Episodes, "files": &Tables(ctx, d).MediaFiles, "file episodes": &Tables(ctx, d).MediaFileEpisodes,
		"request items": &Tables(ctx, d).RequestItems, "languages": &Tables(ctx, d).Languages,
	} {
		if n, err := table.Count(ctx); err != nil || n != 1 {
			t.Errorf("%s = %d, %v; want 1", name, n, err)
		}
	}
}

// assertSchema fails when a new migration is necessary to make the database agree with the models.
func assertSchema(t *testing.T, d *DB) {
	t.Helper()
	ctx := t.Context()
	fromModels, err := ant.SchemaOf[models.Tables](sqlite.Dialect)
	if err != nil {
		t.Fatal(err)
	}
	dialect, err := ant.MigrationsOf(sqlite.Dialect)
	if err != nil {
		t.Fatal(err)
	}
	live, err := dialect.Inspector.Inspect(ctx, dialect, d.writer, fromModels.Schemas)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := d.writer.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func(conn *sql.Conn) { _ = conn.Close() }(conn)
	want, err := dialect.Inspector.Canonical(ctx, dialect, conn, fromModels)
	if err != nil {
		t.Fatal(err)
	}
	schema.Reconcile(dialect, live, want)
	plan, err := schema.Diff(live, want)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range plan.Changes {
		if dropped, ok := change.(schema.DropTable); !ok || dropped.Table.Name != "ant_migrations" && dropped.Table.Name != "ant_migration_lock" {
			t.Errorf("the schema differs from the models: %#v", change)
		}
	}
}
