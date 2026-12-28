package clients

import (
	"context"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

// JellyfinAuth is implemented by internal/clients/jellyfin. The Jellyfin access token returned at
// login is discarded; Magpie talks to Jellyfin with the API key in platform connection config.
type JellyfinAuth interface {
	// AuthenticateByName calls POST /Users/AuthenticateByName.
	// ErrInvalidCredentials on 401, ErrUnavailable on network/5xx.
	AuthenticateByName(ctx context.Context, username, password string) (JellyfinUser, error)
	// QuickConnectEnabled calls GET /QuickConnect/Enabled.
	QuickConnectEnabled(ctx context.Context) (bool, error)
	// QuickConnectInitiate calls POST /QuickConnect/Initiate. Code is 6 digits, valid 10 minutes.
	QuickConnectInitiate(ctx context.Context) (QuickConnect, error)
	// QuickConnectPoll calls GET /QuickConnect/Connect?secret=. ErrExpired once Jellyfin forgets the secret.
	QuickConnectPoll(ctx context.Context, secret string) (authenticated bool, err error)
	// AuthenticateWithQuickConnect calls POST /Users/AuthenticateWithQuickConnect.
	AuthenticateWithQuickConnect(ctx context.Context, secret string) (JellyfinUser, error)
}

// JellyfinFilter is implemented by internal/clients/jellyfin.
type JellyfinFilter interface {
	// ShowOnlyOwnTitles limits the Jellyfin user to the items tagged for the Magpie user when on, and removes
	// that limit when off. ErrUnavailable on network/5xx.
	ShowOnlyOwnTitles(ctx context.Context, jellyfinUser string, user domain.UserID, on bool) error
}

// JellyfinServer is implemented by internal/clients/jellyfin.
type JellyfinServer interface {
	// ServerID calls GET /System/Info. ErrUnavailable on network/5xx.
	ServerID(ctx context.Context) (string, error)
	// User calls GET /Users/{id}. ErrUnavailable for an unknown user and on network/5xx.
	User(ctx context.Context, id string) (JellyfinUser, error)
}

type QuickConnect struct {
	Code, Secret string
	ExpiresAt    time.Time
}

type JellyfinUser struct {
	ID, Name                    string
	IsAdministrator, IsDisabled bool
}

// The client sees only these texts, and not the error that an adapter wraps.
var (
	ErrInvalidCredentials          = apperr.New(apperr.KindUnauthorized, "invalid_credentials", "wrong Jellyfin username or password")
	ErrIdentityJellyfinUnavailable = apperr.New(apperr.KindUnavailable, "jellyfin_unavailable", "Jellyfin is not reachable; the local admin can still sign in")
	ErrExpired                     = apperr.New(apperr.KindGone, "quick_connect_expired", "the Quick Connect code expired; start again")
)
