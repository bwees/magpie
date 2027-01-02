// Command schema writes the migrations. Run it with `mise run schema`.
package main

import (
	"database/sql"

	"magpie/internal/database/migrations"
	"magpie/internal/database/models"

	"github.com/ncruces/go-sqlite3/driver"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"
)

func main() {
	sql.Register(sqlite.Dialect.DriverName(), &driver.SQLite{})
	config := migrations.Config()
	config.FS, config.Dir = nil, migrations.Dir
	migrate.Main[models.Tables](sqlite.Dialect, config)
}
