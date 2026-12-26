package services

import (
	"context"
	"errors"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
)

var (
	ErrLastAdmin        = apperr.New(apperr.KindConflict, "last_admin", "at least one enabled admin must remain")
	ErrLocalAdminLocked = apperr.New(apperr.KindConflict, "local_admin_locked", "the local admin can't be demoted or disabled")
	ErrOwnAccount       = apperr.New(apperr.KindForbidden, "own_account", "you can't change your own role or permissions")
	ErrNoSuchUser       = apperr.NotFound("no such user")
)

func (s *IdentityService) Users(ctx context.Context) ([]domain.UserDetails, error) {
	rows, err := s.users.AllRows(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]domain.UserDetails, 0, len(rows))
	for _, row := range rows {
		users = append(users, row.Details())
	}
	return users, nil
}

// UpdateUser applies an admin's change. Disabling a user signs them out everywhere.
func (s *IdentityService) UpdateUser(ctx context.Context, principal domain.Principal, id domain.UserID, change domain.UserChange) (domain.UserDetails, error) {
	var updated models.UserRow
	err := s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.users.UserRow(ctx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNoSuchUser
		}
		if err != nil {
			return err
		}
		updated = current.With(change)
		if err := s.checkChange(ctx, principal, current, updated); err != nil {
			return err
		}
		if updated == current {
			return nil
		}
		if err := s.users.SaveAccess(ctx, updated); err != nil {
			return err
		}
		if updated.Disabled && !current.Disabled {
			if err := s.endSessions(ctx, id, ""); err != nil {
				return err
			}
		}
		return s.events.Publish(ctx, events.AccessChanged{User: id})
	})
	return updated.Details(), err
}

// checkChange enforces the invariants in order: the last admin stays, the local admin is fixed,
// and nobody edits their own account.
func (s *IdentityService) checkChange(ctx context.Context, principal domain.Principal, current, updated models.UserRow) error {
	if current.EnabledAdmin() && !updated.EnabledAdmin() {
		admins, err := s.users.EnabledAdminCount(ctx)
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

func (s *IdentityService) Defaults(ctx context.Context) (domain.Permissions, error) {
	return defaultsKey.Get(ctx, s.settings)
}

func (s *IdentityService) SetDefaults(ctx context.Context, defaults domain.Permissions) error {
	return defaultsKey.Set(ctx, s.settings, defaults)
}

func (s *IdentityService) SignInSettings(ctx context.Context) (SignInSettings, error) {
	return signInSettingsKey.Get(ctx, s.settings)
}

func (s *IdentityService) SetSignInSettings(ctx context.Context, signIn SignInSettings) error {
	return signInSettingsKey.Set(ctx, s.settings, signIn)
}
