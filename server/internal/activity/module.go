package activity

import (
	"embed"
	"io/fs"

	"magpie/internal/platform/db"
	"magpie/internal/platform/owner"

	"github.com/bwees/gusset"
)

const migrationsDir = "migrations"

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// Migrations are Activity's goose files.
func Migrations() db.MigrationSet {
	sub, err := fs.Sub(embeddedMigrations, migrationsDir)
	if err != nil {
		panic(err) // the directory is embedded at build time, so this cannot fail
	}
	return db.MigrationSet{Owner: owner.Activity, FS: sub}
}

// Module has the constructors of Activity.
var Module = gusset.Module{Name: "activity", Layers: gusset.Layers{
	"controller": {NewController},
	"service":    {NewService, NewLiveProgress},
	"repository": {NewRepository},
}}
