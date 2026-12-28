package models

import (
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/secret"
	"github.com/bwees/gusset/session"
	"github.com/skudra-go/ant"
)

type UserRow struct {
	ID                 domain.UserID
	Username           string
	DisplayName        string
	Role               domain.Role
	JellyfinUserID     *string
	IsLocalAdmin       bool
	PasswordHash       *string
	AutoApproveMovies  bool
	AutoApproveTV      bool
	ViewOthersRequests bool
	ReportIssues       bool
	ManageFiles        bool
	OnlyOwnTitles      bool
	Disabled           bool
	CreatedAt          time.Time
	LastLoginAt        *time.Time
}

func (UserRow) Configure(b *ant.ModelBuilder[UserRow]) {
	b.Table("identity_users")
	b.NoTimestamps()
	b.Column(&Users.Username).Collation("NOCASE")
	b.Index(&Users.IsLocalAdmin).Unique().Where("is_local_admin").Name("identity_users_single_local_admin")
	b.Column(&Users.Username).Unique()
	b.Column(&Users.JellyfinUserID).Unique()
	b.Check("identity_users_role_check", "role IN ('ADMIN', 'REQUESTER')")
}

func (r UserRow) User() domain.User {
	u := domain.User{
		ID:             r.ID,
		Username:       r.Username,
		DisplayName:    r.DisplayName,
		Role:           r.Role,
		JellyfinUserID: r.JellyfinUserID,
		LocalAdmin:     r.IsLocalAdmin,
		Disabled:       r.Disabled,
		OnlyOwnTitles:  r.OnlyOwnTitles,
		Permissions: domain.Permissions{
			AutoApproveMovies:  r.AutoApproveMovies,
			AutoApproveTV:      r.AutoApproveTV,
			ViewOthersRequests: r.ViewOthersRequests,
			ReportIssues:       r.ReportIssues,
			ManageFiles:        r.ManageFiles,
		},
	}
	if u.IsAdmin() {
		u.Permissions = domain.AllPermissions
	}
	return u
}

func (r UserRow) Details() domain.UserDetails {
	return domain.UserDetails{User: r.User(), CreatedAt: r.CreatedAt, LastLoginAt: r.LastLoginAt}
}

// PasswordMatches needs the same time without a hash, so nobody can find out the username.
func (r UserRow) PasswordMatches(password string) bool {
	hash := ""
	if r.PasswordHash != nil {
		hash = *r.PasswordHash
	}
	return secret.CheckPassword(password, hash)
}

func (r UserRow) EnabledAdmin() bool {
	return r.Role == domain.RoleAdmin && !r.Disabled
}

// With returns r with the set fields of change applied.
func (r UserRow) With(change domain.UserChange) UserRow {
	for field, value := range map[*bool]*bool{
		&r.AutoApproveMovies:  change.AutoApproveMovies,
		&r.AutoApproveTV:      change.AutoApproveTV,
		&r.ViewOthersRequests: change.ViewOthersRequests,
		&r.ReportIssues:       change.ReportIssues,
		&r.ManageFiles:        change.ManageFiles,
		&r.Disabled:           change.Disabled,
	} {
		if value != nil {
			*field = *value
		}
	}
	if change.Role != nil {
		r.Role = *change.Role
	}
	return r
}

// APIKeyRow has only the hash of the key, so a backup has no usable key.
type APIKeyRow struct {
	ID        domain.APIKeyID
	UserID    domain.UserID
	User      *UserRow `json:"-"`
	Name      string
	TokenHash string
	CreatedAt time.Time
}

func (APIKeyRow) Configure(b *ant.ModelBuilder[APIKeyRow]) {
	b.Table("identity_api_keys")
	b.NoTimestamps()
	b.Column(&APIKeys.TokenHash).Unique()
	b.BelongsTo(&APIKeys.User).OnDelete(ant.Cascade)
}

func (r APIKeyRow) Key() domain.APIKey {
	return domain.APIKey{ID: r.ID, Name: r.Name, Owner: r.User.DisplayName, CreatedAt: r.CreatedAt}
}

// Session is one device that is signed in.
type Session struct {
	session.Fields
	UserID    domain.UserID
	User      *UserRow `json:"-"`
	UserAgent string
}

func (Session) Configure(b *ant.ModelBuilder[Session]) {
	b.Table("identity_sessions")
	b.Key(&Sessions.TokenHash)
	b.Index(&Sessions.UserID).Name("identity_sessions_user")
	b.BelongsTo(&Sessions.User).OnDelete(ant.Cascade).NoIndex()
}
