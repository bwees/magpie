package requests

import (
	"context"
	"errors"

	"magpie/internal/domain"
)

// JellyfinTags is implemented by internal/adapters/jellyfin. It gives each Jellyfin item one tag per owner
// of its Title, so a Jellyfin user who shows only their own titles sees the items they own. The tags also go
// into the item's NFO file, which Jellyfin reads again on every metadata refresh, so a refresh keeps them.
type JellyfinTags interface {
	// TagTitle sets the owner tags on the Title's Jellyfin items. ErrNotInJellyfin when Jellyfin has no item
	// for the Title yet, or when a movie has no item for any of Paths.
	TagTitle(ctx context.Context, title TitleTags) error
	// TagLibrary sets the owner tags on every Jellyfin movie and series, and removes them from items that
	// match none of the titles.
	TagLibrary(ctx context.Context, titles []TitleTags) error
}

// TitleTags is a Title, its owners, and the paths of its files in the library.
type TitleTags struct {
	Kind   domain.MediaKind
	Tmdb   domain.TmdbID
	Owners []domain.UserID
	Paths  []string
}

var (
	ErrNotInJellyfin = errors.New("jellyfin: no item for the title yet")
	// ErrJellyfinOff is a Jellyfin connection that is not set up.
	ErrJellyfinOff = errors.New("jellyfin: no connection is set up")
)
