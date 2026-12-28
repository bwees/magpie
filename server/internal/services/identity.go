package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/secret"
	"github.com/bwees/gusset/session"
)

// MinPasswordLength counts characters, not bytes.
const MinPasswordLength = 12

var (
	ErrSetupComplete    = apperr.New(apperr.KindConflict, "setup_complete", "an admin already exists")
	ErrWeakPassword     = apperr.New(apperr.KindInvalid, "weak_password", fmt.Sprintf("password must be at least %d characters", MinPasswordLength))
	ErrWrongCredentials = apperr.New(apperr.KindUnauthorized, "invalid_credentials", "wrong username or password")
	ErrTooManySignIns   = apperr.New(apperr.KindTooManyRequests, "too_many_sign_ins", "too many failed sign-ins; try again in a few minutes")
	ErrNotLocalAdmin    = apperr.New(apperr.KindForbidden, "not_local_admin", "only the local admin has a password in Magpie")
	ErrSignedOut        = apperr.Unauthorized("sign in first")
	ErrUsernameRequired = apperr.InvalidField("username", "is required")
)

// IdentityService signs users in, and keeps the users.
type IdentityService struct {
	*Base
	sessions      *session.Sessions[models.Session]
	jellyfin      clients.JellyfinAuth
	filter        clients.JellyfinFilter
	server        clients.JellyfinServer
	limiter       *signInLimiter
	quickConnects *quickConnects
	// adminExists only ever turns true: the last admin can't be removed.
	adminExists atomic.Bool
}

func NewIdentityService(
	base *Base, sessions *session.Sessions[models.Session], jellyfin clients.JellyfinAuth, filter clients.JellyfinFilter,
	server clients.JellyfinServer,
) *IdentityService {
	return &IdentityService{
		Base: base, sessions: sessions, jellyfin: jellyfin, filter: filter, server: server,
		limiter: newSignInLimiter(base.clock), quickConnects: newQuickConnects(base.clock),
	}
}

// SetupRequired reports whether no admin exists yet, in which case only setup may run.
func (s *IdentityService) SetupRequired(ctx context.Context) (bool, error) {
	if s.adminExists.Load() {
		return false, nil
	}
	exists, err := s.users.AdminExists(ctx)
	if err != nil {
		return false, err
	}
	if exists {
		s.adminExists.Store(true)
	}
	return !exists, nil
}

// SetupAdmin creates the local admin and signs them in. It fails with ErrSetupComplete once any admin exists.
func (s *IdentityService) SetupAdmin(ctx context.Context, username, password, userAgent string) (domain.User, gusset.Secret, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return domain.User{}, "", ErrUsernameRequired
	}
	if err := checkPasswordStrength(password); err != nil {
		return domain.User{}, "", err
	}
	hash := secret.HashPassword(password)
	now := s.clock.Now()
	row := models.UserRow{
		ID:           domain.NewID[domain.UserID](),
		Username:     username,
		DisplayName:  username,
		Role:         domain.RoleAdmin,
		IsLocalAdmin: true,
		PasswordHash: &hash,
		ReportIssues: true,
		CreatedAt:    now,
		LastLoginAt:  &now,
	}
	var token gusset.Secret
	err := s.db.Write(ctx, func(ctx context.Context) error {
		exists, err := s.users.AdminExists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return ErrSetupComplete
		}
		if err := s.users.InsertUser(ctx, row); err != nil {
			return err
		}
		if err := setupProgressKey.Set(ctx, s.settings, startedSetup()); err != nil {
			return err
		}
		if token, err = s.sessions.Start(ctx, &models.Session{UserID: row.ID, UserAgent: userAgent}); err != nil {
			return err
		}
		return s.events.Publish(ctx, events.UserCreated{User: row.ID, Role: row.Role, Source: events.UserSourceLocal})
	})
	if err != nil {
		return domain.User{}, "", err
	}
	s.adminExists.Store(true)
	return row.User(), token, nil
}

// SignInLocal checks the local admin's password. Ten failures from one IP inside the window block that IP.
func (s *IdentityService) SignInLocal(ctx context.Context, clientIP, username, password, userAgent string) (domain.User, gusset.Secret, error) {
	if !s.limiter.Allowed(clientIP) {
		return domain.User{}, "", ErrTooManySignIns
	}
	row, err := s.users.LocalAdminByUsername(ctx, strings.TrimSpace(username))
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return domain.User{}, "", err
	}
	if !row.PasswordMatches(password) {
		s.limiter.Failed(clientIP)
		return domain.User{}, "", ErrWrongCredentials
	}

	var token gusset.Secret
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.users.SetLastLogin(ctx, row.ID, s.clock.Now()); err != nil {
			return err
		}
		token, err = s.sessions.Start(ctx, &models.Session{UserID: row.ID, UserAgent: userAgent})
		return err
	})
	return row.User(), token, err
}

// Authenticate returns the user behind a session token.
func (s *IdentityService) Authenticate(ctx context.Context, token string) (domain.Principal, error) {
	found, err := s.sessions.Find(ctx, token)
	if err != nil {
		return domain.Principal{}, err
	}
	if found.User.Disabled {
		return domain.Principal{}, ErrSignedOut
	}
	principal := found.User.User().Principal()
	principal.Session = found.TokenHash
	return principal, nil
}

// SignOut ends the session behind token.
func (s *IdentityService) SignOut(ctx context.Context, token string) error {
	current, err := s.sessions.Find(ctx, token)
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error { return s.sessions.End(ctx, current) })
}

// Me returns the signed-in user with effective permissions.
func (s *IdentityService) Me(ctx context.Context, principal domain.Principal) (domain.User, error) {
	return s.users.User(ctx, principal.User)
}

// SetOnlyOwnTitles saves the user's choice to see only the titles in their library. Their Jellyfin account
// changes first, so a Jellyfin error leaves the choice as it was.
func (s *IdentityService) SetOnlyOwnTitles(ctx context.Context, principal domain.Principal, on bool) (domain.User, error) {
	user, err := s.users.User(ctx, principal.User)
	if err != nil {
		return domain.User{}, err
	}
	if user.JellyfinUserID != nil {
		if err := s.filter.ShowOnlyOwnTitles(ctx, *user.JellyfinUserID, user.ID, on); err != nil {
			return domain.User{}, err
		}
	}
	if err := s.db.Write(ctx, func(ctx context.Context) error { return s.users.SetOnlyOwnTitles(ctx, user.ID, on) }); err != nil {
		return domain.User{}, err
	}
	user.OnlyOwnTitles = on
	return user, nil
}

// ChangeLocalAdminPassword replaces the local admin's password and signs out their other sessions.
func (s *IdentityService) ChangeLocalAdminPassword(ctx context.Context, principal domain.Principal, token, current, next string) error {
	row, err := s.users.UserRow(ctx, principal.User)
	if err != nil {
		return err
	}
	if !row.IsLocalAdmin {
		return ErrNotLocalAdmin
	}
	if !row.PasswordMatches(current) {
		return ErrWrongCredentials
	}
	if err := checkPasswordStrength(next); err != nil {
		return err
	}
	hash := secret.HashPassword(next)
	return s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.users.SetPasswordHash(ctx, row.ID, hash); err != nil {
			return err
		}
		return s.endSessions(ctx, row.ID, secret.HashToken(token))
	})
}

// endSessions signs the user out on each device, except the one with the hash except.
func (s *IdentityService) endSessions(ctx context.Context, user domain.UserID, except string) error {
	sessions, err := s.devices.OfUser(ctx, user, except)
	if err != nil {
		return err
	}
	return s.sessions.End(ctx, sessions...)
}

func checkPasswordStrength(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	return nil
}
