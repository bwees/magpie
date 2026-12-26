package subtitles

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

// Module has the constructors of Subtitles.
var Module = gusset.Module{Name: string(owner.Subtitles), Layers: gusset.Layers{
	"controller": {NewController},
	"service":    {NewService},
	"repository": {NewRepository},
}}

// Migrations is Subtitles' goose directory.
func Migrations() db.MigrationSet {
	sub, err := fs.Sub(embeddedMigrations, migrationsDir)
	if err != nil {
		panic(err) // the directory is embedded at build time, so this cannot fail
	}
	return db.MigrationSet{Owner: owner.Subtitles, FS: sub}
}
