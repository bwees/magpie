package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"magpie/internal/domain"
	"magpie/internal/identity/api"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/secret"
	"github.com/bwees/gusset/session"
	"gorm.io/gorm"
)

// MinPasswordLength counts characters, not bytes.
const MinPasswordLength = 12

var (
	ErrSetupComplete    = apperr.New(apperr.KindConflict, "setup_complete", "an admin already exists")
	ErrWeakPassword     = apperr.New(apperr.KindInvalid, "weak_password", fmt.Sprintf("password must be at least %d characters", MinPasswordLength))
	ErrWrongCredentials = apperr.New(apperr.KindUnauthorized, "invalid_credentials", "wrong username or password")
	ErrTooManySignIns   = apperr.New(apperr.KindTooManyRequests, "too_many_sign_ins", "too many failed sign-ins; try again in a few minutes")
	ErrNotLocalAdmin    = apperr.New(apperr.KindForbidden, "not_local_admin", "only the local admin has a password in Magpie")
	ErrUsernameRequired = apperr.InvalidField("username", "is required")
)

type Service struct {
	db            *db.DB
	events        *gusset.Events
	clock         *gusset.Clock
	repo          *Repository
	devices       *SessionRepository
	sessions      *session.Sessions[Session]
	jellyfin      JellyfinAuth
	filter        JellyfinFilter
	store         *settings.Store
	limiter       *signInLimiter
	quickConnects *quickConnects
	// adminExists only ever turns true: the last admin can't be removed.
	adminExists atomic.Bool
}

func NewService(
	d *db.DB,
	events *gusset.Events,
	clock *gusset.Clock,
	repo *Repository,
	devices *SessionRepository,
	sessions *session.Sessions[Session],
	jellyfin JellyfinAuth,
	filter JellyfinFilter,
	store *settings.Store,
) *Service {
	return &Service{
		db:            d,
		events:        events,
		clock:         clock,
		repo:          repo,
		devices:       devices,
		sessions:      sessions,
		jellyfin:      jellyfin,
		filter:        filter,
		store:         store,
		limiter:       newSignInLimiter(clock),
		quickConnects: newQuickConnects(clock),
	}
}

// SetupRequired reports whether no admin exists yet, in which case only setup may run.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	if s.adminExists.Load() {
		return false, nil
	}
	exists, err := s.repo.adminExists(ctx)
	if err != nil {
		return false, err
	}
	if exists {
		s.adminExists.Store(true)
	}
	return !exists, nil
}

// SetupAdmin creates the local admin and signs them in. It fails with ErrSetupComplete once any admin exists.
func (s *Service) SetupAdmin(ctx context.Context, username, password, userAgent string) (api.User, gusset.Secret, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return api.User{}, "", ErrUsernameRequired
	}
	if err := checkPasswordStrength(password); err != nil {
		return api.User{}, "", err
	}
	hash := secret.HashPassword(password)
	now := s.clock.Now()
	row := userRow{
		ID:           domain.NewID[domain.UserID](),
		Username:     username,
		DisplayName:  username,
		Role:         api.RoleAdmin,
		IsLocalAdmin: true,
		PasswordHash: &hash,
		ReportIssues: true,
		CreatedAt:    now,
		LastLoginAt:  &now,
	}
	var token gusset.Secret
	err := s.db.Write(ctx, func(ctx context.Context) error {
		exists, err := s.repo.adminExists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return ErrSetupComplete
		}
		if err := s.repo.insertUser(ctx, row); err != nil {
			return err
		}
		if err := setupProgressKey.Set(ctx, s.store, startedSetup()); err != nil {
			return err
		}
		if token, err = s.sessions.Start(ctx, &Session{UserID: row.ID, UserAgent: userAgent}); err != nil {
			return err
		}
		return s.events.Publish(ctx, api.UserCreated{User: row.ID, Role: row.Role, Source: api.UserSourceLocal})
	})
	if err != nil {
		return api.User{}, "", err
	}
	s.adminExists.Store(true)
	return row.user(), token, nil
}

// SignInLocal checks the local admin's password. Ten failures from one IP inside the window block that IP.
func (s *Service) SignInLocal(ctx context.Context, clientIP, username, password, userAgent string) (api.User, gusset.Secret, error) {
	if !s.limiter.Allowed(clientIP) {
		return api.User{}, "", ErrTooManySignIns
	}
	row, err := s.repo.localAdminByUsername(ctx, strings.TrimSpace(username))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return api.User{}, "", err
	}
	if !row.passwordMatches(password) {
		s.limiter.Failed(clientIP)
		return api.User{}, "", ErrWrongCredentials
	}

	var token gusset.Secret
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.repo.setLastLogin(ctx, row.ID, s.clock.Now()); err != nil {
			return err
		}
		token, err = s.sessions.Start(ctx, &Session{UserID: row.ID, UserAgent: userAgent})
		return err
	})
	return row.user(), token, err
}

// SignOut ends the session behind token.
func (s *Service) SignOut(ctx context.Context, token string) error {
	current, err := s.sessions.Find(ctx, token)
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error { return s.sessions.End(ctx, current) })
}

// Me returns the signed-in user with effective permissions.
func (s *Service) Me(ctx context.Context, principal domain.Principal) (api.User, error) {
	return s.repo.User(ctx, principal.User)
}

// SetOnlyOwnTitles saves the user's choice to see only the titles in their library. Their Jellyfin account
// changes first, so a Jellyfin error leaves the choice as it was.
func (s *Service) SetOnlyOwnTitles(ctx context.Context, principal domain.Principal, on bool) (api.User, error) {
	user, err := s.repo.User(ctx, principal.User)
	if err != nil {
		return api.User{}, err
	}
	if user.JellyfinUserID != nil {
		if err := s.filter.ShowOnlyOwnTitles(ctx, *user.JellyfinUserID, user.ID, on); err != nil {
			return api.User{}, err
		}
	}
	if err := s.db.Write(ctx, func(ctx context.Context) error { return s.repo.setOnlyOwnTitles(ctx, user.ID, on) }); err != nil {
		return api.User{}, err
	}
	user.OnlyOwnTitles = on
	return user, nil
}

// ChangeLocalAdminPassword replaces the local admin's password and signs out their other sessions.
func (s *Service) ChangeLocalAdminPassword(ctx context.Context, principal domain.Principal, token, current, next string) error {
	row, err := s.repo.userRow(ctx, principal.User)
	if err != nil {
		return err
	}
	if !row.IsLocalAdmin {
		return ErrNotLocalAdmin
	}
	if !row.passwordMatches(current) {
		return ErrWrongCredentials
	}
	if err := checkPasswordStrength(next); err != nil {
		return err
	}
	hash := secret.HashPassword(next)
	return s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.repo.setPasswordHash(ctx, row.ID, hash); err != nil {
			return err
		}
		return s.endSessions(ctx, row.ID, secret.HashToken(token))
	})
}

// endSessions signs the user out on each device, except the one with the hash except.
func (s *Service) endSessions(ctx context.Context, user domain.UserID, except string) error {
	sessions, err := s.devices.ofUser(ctx, user, except)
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
