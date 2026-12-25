package transcode

import (
	"embed"
	"io/fs"

	"magpie/internal/platform/db"
	"magpie/internal/platform/owner"

	"github.com/bwees/gusset"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

const migrationsDir = "migrations"

// Migrations is Transcode's goose directory.
func Migrations() db.MigrationSet {
	sub, err := fs.Sub(embeddedMigrations, migrationsDir)
	if err != nil {
		panic(err) // the directory is embedded at build time, so this cannot fail
	}
	return db.MigrationSet{Owner: owner.Transcode, FS: sub}
}

// Module has the constructors of Transcode.
var Module = gusset.Module{Name: "transcode", Layers: gusset.Layers{
	"controller": {NewController, NewAgentSocket, NewTransfers},
	"service": {
		NewAgentService, NewJobService, NewLoop,
		NewAgentHub, NewTransferGate, NewLifetime, NewWake, func() Timings { return DefaultTimings },
	},
	"repository": {NewAgentRepository, NewJobRepository},
}}
