package app

import (
	"context"

	"magpie/internal/identity"
	"magpie/internal/library"

	"go.uber.org/fx"
)

// SetupPorts gives the setup wizard in Identity what it checks in other contexts.
var SetupPorts = fx.Provide(
	func(repo *library.Repository) identity.RootFolderChecker { return libraryRootFolders{repo: repo} },
)

type libraryRootFolders struct {
	repo *library.Repository
}

func (f libraryRootFolders) HasRootFolder(ctx context.Context) (bool, error) {
	folders, err := f.repo.RootFolders(ctx)
	return len(folders) > 0, err
}
