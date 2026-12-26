package database

import (
	"embed"
	"io/fs"

	"magpie/internal/owner"
)

//go:embed migrations
var embeddedMigrations embed.FS

// MigrationSet is one owner's goose directory. Each owner keeps its own version table.
type MigrationSet struct {
	Owner owner.Name
	FS    fs.FS
}

// Migrations has the directory of each owner, in the order in which they run.
func Migrations() []MigrationSet {
	sets := make([]MigrationSet, 0, len(owner.All))
	for _, name := range owner.All {
		sub, err := fs.Sub(embeddedMigrations, "migrations/"+string(name))
		if err != nil {
			panic(err) // the directory is embedded at build time, so this cannot fail
		}
		sets = append(sets, MigrationSet{Owner: name, FS: sub})
	}
	return sets
}
