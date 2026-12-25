package acquisition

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

// Module has the constructors of Acquisition.
var Module = gusset.Module{Name: "acquisition", Layers: gusset.Layers{
	"controller": {
		NewController, NewQualityController, NewSearchController, NewAutomaticSearchController, NewDownloadController, NewCutoffController,
	},
	"service":    {NewService, NewQualityService, NewTrashSyncService, NewSearchService, NewDownloadService, NewCutoffService},
	"repository": {NewRepository, NewQualityRepository, NewReader, NewImporter, NewSearchRegistry, NewSearchQueue},
}}

// Migrations is Acquisition's goose directory.
func Migrations() db.MigrationSet {
	sub, err := fs.Sub(embeddedMigrations, migrationsDir)
	if err != nil {
		panic(err) // the directory is embedded at build time, so this cannot fail
	}
	return db.MigrationSet{Owner: owner.Acquisition, FS: sub}
}
