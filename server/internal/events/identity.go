package events

import (
	"magpie/internal/domain"
)

const TypeUserCreated = "identity.UserCreated"

// UserCreated.Source values.
const (
	UserSourceLocal    = "LOCAL"
	UserSourceJellyfin = "JELLYFIN"
)

// UserCreated: Emitted once when a user row is first created (setup, first Jellyfin sign-in).
type UserCreated struct {
	User   domain.UserID `json:"user"`
	Role   domain.Role   `json:"role"`
	Source string        `json:"source"` // UserSourceLocal | UserSourceJellyfin
}

func (UserCreated) Type() string { return TypeUserCreated }

func (UserCreated) Recorded() bool { return true }

const TypeAccessChanged = "identity.AccessChanged"

// AccessChanged says that a user has other rights now, so their live connections must start again.
type AccessChanged struct {
	User domain.UserID `json:"user"`
}

func (AccessChanged) Type() string { return TypeAccessChanged }

func (AccessChanged) Recorded() bool { return false }

// IdentityMessages lists every event and command this package declares, for the bus registry and the live schemas.
func IdentityMessages() []domain.Message {
	return []domain.Message{UserCreated{}, AccessChanged{}}
}
