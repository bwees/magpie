package models

import (
	"time"

	"github.com/skudra-go/ant"
)

type ArrImportSessionRow struct {
	ID        int
	Session   string
	UpdatedAt time.Time
}

func (ArrImportSessionRow) Configure(b *ant.ModelBuilder[ArrImportSessionRow]) {
	b.Table("platform_migration")
	b.Key(&ArrImportSessions.ID).NotGenerated()
	b.NoTimestamps()
	b.Check("platform_migration_id_check", "id = 1")
	b.Check("platform_migration_session_check", "json_valid(session)")
}
