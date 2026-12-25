package models

import (
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/secret"
	"github.com/bwees/gusset/session"
)

type UserRow struct {
	ID                 domain.UserID `gorm:"primaryKey"`
	Username           string
	DisplayName        string
	Role               domain.Role
	JellyfinUserID     *string `gorm:"column:jellyfin_user_id"`
	IsLocalAdmin       bool
	PasswordHash       *string
	AutoApproveMovies  bool
	AutoApproveTV      bool `gorm:"column:auto_approve_tv"`
	ViewOthersRequests bool
	ReportIssues       bool
	ManageFiles        bool
	OnlyOwnTitles      bool
	Disabled           bool
	CreatedAt          time.Time
	LastLoginAt        *time.Time
}

func (UserRow) TableName() string { return "identity_users" }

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

// Session is one device that is signed in.
type Session struct {
	session.Fields
	UserID    domain.UserID
	User      UserRow `json:"-"`
	UserAgent string
}

func (Session) TableName() string { return "identity_sessions" }
