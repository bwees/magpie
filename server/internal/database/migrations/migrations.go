// Package migrations has the schema of Magpie as ant migrations. To change it, change the models and run
// `mise run schema <name>`.
package migrations

import (
	"database/sql"
	"embed"
	"io/fs"

	"github.com/ncruces/go-sqlite3/driver"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"
)

// Dir has the migrations when a command runs in the folder server.
const Dir = "internal/database/migrations"

//go:embed versions
var files embed.FS

// ant opens its own connection for a command, with this name for the driver.
func init() { sql.Register(sqlite.Dialect.DriverName(), &driver.SQLite{}) }

func Config() migrate.Config { return migrate.Config{FS: fs.FS(files), Name: migrate.Timestamped} }

// Initial is the SQL of the first migration.
func Initial() (string, error) {
	script, err := files.ReadFile("versions/20261225223802_initial.up.sql")
	return string(script), err
}
