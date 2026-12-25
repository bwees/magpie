package identity

import (
	"context"
	"errors"
	"time"

	"magpie/internal/domain"
	"magpie/internal/identity/api"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
)

var (
	ErrLastAdmin        = apperr.New(apperr.KindConflict, "last_admin", "at least one enabled admin must remain")
	ErrLocalAdminLocked = apperr.New(apperr.KindConflict, "local_admin_locked", "the local admin can't be demoted or disabled")
	ErrOwnAccount       = apperr.New(apperr.KindForbidden, "own_account", "you can't change your own role or permissions")
	ErrNoSuchUser       = apperr.NotFound("no such user")
)

// UserChange holds the fields an admin changes; nil fields stay as they are.
type UserChange struct {
	Role               *api.Role `json:"role,omitzero"`
	AutoApproveMovies  *bool     `json:"autoApproveMovies,omitzero"`
	AutoApproveTV      *bool     `json:"autoApproveTv,omitzero"`
	ViewOthersRequests *bool     `json:"viewOthersRequests,omitzero"`
	ReportIssues       *bool     `json:"reportIssues,omitzero"`
	ManageFiles        *bool     `json:"manageFiles,omitzero"`
	Disabled           *bool     `json:"disabled,omitzero"`
}

// UserDetails is a user as the admin Users screen shows them.
type UserDetails struct {
	api.User
	CreatedAt   time.Time
	LastLoginAt *time.Time
}

func (s *Service) Users(ctx context.Context) ([]UserDetails, error) {
	rows, err := s.repo.allRows(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]UserDetails, 0, len(rows))
	for _, row := range rows {
		users = append(users, row.details())
	}
	return users, nil
}

// UpdateUser applies an admin's change. Disabling a user signs them out everywhere.
func (s *Service) UpdateUser(ctx context.Context, principal domain.Principal, id domain.UserID, change UserChange) (UserDetails, error) {
	var updated userRow
	err := s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.repo.userRow(ctx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNoSuchUser
		}
		if err != nil {
			return err
		}
		updated = current.with(change)
		if err := s.checkChange(ctx, principal, current, updated); err != nil {
			return err
		}
		if updated == current {
			return nil
		}
		if err := s.repo.saveAccess(ctx, updated); err != nil {
			return err
		}
		if updated.Disabled && !current.Disabled {
			if err := s.endSessions(ctx, id, ""); err != nil {
				return err
			}
		}
		return s.events.Publish(ctx, api.AccessChanged{User: id})
	})
	return updated.details(), err
}

// checkChange enforces the invariants in order: the last admin stays, the local admin is fixed,
// and nobody edits their own account.
func (s *Service) checkChange(ctx context.Context, principal domain.Principal, current, updated userRow) error {
	if current.enabledAdmin() && !updated.enabledAdmin() {
		admins, err := s.repo.enabledAdminCount(ctx)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if current.IsLocalAdmin {
		return ErrLocalAdminLocked
	}
	if current.ID == principal.User {
		return ErrOwnAccount
	}
	return nil
}

func (s *Service) Defaults(ctx context.Context) (api.Permissions, error) {
	return defaultsKey.Get(ctx, s.store)
}

func (s *Service) SetDefaults(ctx context.Context, defaults api.Permissions) error {
	return defaultsKey.Set(ctx, s.store, defaults)
}

func (s *Service) SignInSettings(ctx context.Context) (SignInSettings, error) {
	return signInSettingsKey.Get(ctx, s.store)
}

func (s *Service) SetSignInSettings(ctx context.Context, signIn SignInSettings) error {
	return signInSettingsKey.Set(ctx, s.store, signIn)
}
