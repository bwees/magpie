package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

// takenUsernameShape keeps a Jellyfin user apart from a Magpie user who already has their name.
const takenUsernameShape = "%s-%s"

var (
	ErrJellyfinSignInOff    = apperr.New(apperr.KindForbidden, "jellyfin_sign_in_off", "Jellyfin sign-in is turned off; the local admin can still sign in")
	ErrJellyfinUserDisabled = apperr.New(apperr.KindForbidden, "jellyfin_user_disabled", "this Jellyfin account is disabled")
	ErrUserDisabled         = apperr.New(apperr.KindForbidden, "user_disabled", "this account is disabled in Magpie; ask an admin")
	ErrQuickConnectOff      = apperr.New(apperr.KindForbidden, "quick_connect_off", "Quick Connect is turned off in Jellyfin")
	ErrQuickConnectPending  = errors.New("identity: Quick Connect is waiting for approval")
)

// SignInMethods says what the sign-in page offers besides the local admin.
type SignInMethods struct {
	Jellyfin          bool
	QuickConnect      bool
	JellyfinReachable bool
}

type QuickConnectStart struct {
	Code      string
	Handle    string
	ExpiresAt time.Time
}

func (s *IdentityService) SignInMethods(ctx context.Context) (SignInMethods, error) {
	allowed, err := s.jellyfinAllowed(ctx)
	if err != nil || !allowed {
		return SignInMethods{}, err
	}
	enabled, err := s.jellyfin.QuickConnectEnabled(ctx)
	return SignInMethods{Jellyfin: true, QuickConnect: err == nil && enabled, JellyfinReachable: err == nil}, nil
}

// SignInJellyfin checks a username and password with Jellyfin. Wrong passwords count towards the rate limit.
func (s *IdentityService) SignInJellyfin(ctx context.Context, clientIP, username, password, userAgent string) (domain.User, gusset.Secret, error) {
	if !s.limiter.Allowed(clientIP) {
		return domain.User{}, "", ErrTooManySignIns
	}
	if err := s.requireJellyfinAllowed(ctx); err != nil {
		return domain.User{}, "", err
	}
	account, err := s.jellyfin.AuthenticateByName(ctx, strings.TrimSpace(username), password)
	if errors.Is(err, clients.ErrInvalidCredentials) {
		s.limiter.Failed(clientIP)
	}
	if err != nil {
		return domain.User{}, "", err
	}
	return s.signInJellyfinAccount(ctx, account, userAgent)
}

// StartQuickConnect asks Jellyfin for a code. The returned handle stands in for Jellyfin's secret.
func (s *IdentityService) StartQuickConnect(ctx context.Context) (QuickConnectStart, error) {
	if err := s.requireJellyfinAllowed(ctx); err != nil {
		return QuickConnectStart{}, err
	}
	enabled, err := s.jellyfin.QuickConnectEnabled(ctx)
	if err != nil {
		return QuickConnectStart{}, err
	}
	if !enabled {
		return QuickConnectStart{}, ErrQuickConnectOff
	}
	qc, err := s.jellyfin.QuickConnectInitiate(ctx)
	if err != nil {
		return QuickConnectStart{}, err
	}
	handle, err := s.quickConnects.add(qc.Secret, qc.ExpiresAt)
	if err != nil {
		return QuickConnectStart{}, err
	}
	return QuickConnectStart{Code: qc.Code, Handle: handle, ExpiresAt: qc.ExpiresAt}, nil
}

// PollQuickConnect signs the user in once they approved the code in Jellyfin. Until then it returns
// ErrQuickConnectPending; once Jellyfin or Magpie forgot the handle, ErrExpired.
func (s *IdentityService) PollQuickConnect(ctx context.Context, handle, userAgent string) (domain.User, gusset.Secret, error) {
	if err := s.requireJellyfinAllowed(ctx); err != nil {
		return domain.User{}, "", err
	}
	secret, ok := s.quickConnects.secret(handle)
	if !ok {
		return domain.User{}, "", clients.ErrExpired
	}
	approved, err := s.jellyfin.QuickConnectPoll(ctx, secret)
	if errors.Is(err, clients.ErrExpired) {
		s.quickConnects.remove(handle)
	}
	if err != nil {
		return domain.User{}, "", err
	}
	if !approved {
		return domain.User{}, "", ErrQuickConnectPending
	}
	account, err := s.jellyfin.AuthenticateWithQuickConnect(ctx, secret)
	if err != nil {
		return domain.User{}, "", err
	}
	s.quickConnects.remove(handle)
	return s.signInJellyfinAccount(ctx, account, userAgent)
}

// signInJellyfinAccount creates the Magpie user on first sign-in and issues a session.
// Jellyfin's IsAdministrator is ignored: only a Magpie admin can promote a user.
func (s *IdentityService) signInJellyfinAccount(ctx context.Context, account clients.JellyfinUser, userAgent string) (domain.User, gusset.Secret, error) {
	if account.IsDisabled {
		return domain.User{}, "", ErrJellyfinUserDisabled
	}
	var (
		row   models.UserRow
		token gusset.Secret
	)
	err := s.db.Write(ctx, func(ctx context.Context) error {
		var err error
		if row, err = s.jellyfinUser(ctx, account); err != nil {
			return err
		}
		if row.Disabled {
			return ErrUserDisabled
		}
		now := s.clock.Now()
		row.DisplayName = account.Name
		row.LastLoginAt = &now
		if err := s.users.RecordLogin(ctx, row.ID, row.DisplayName, now); err != nil {
			return err
		}
		token, err = s.sessions.Start(ctx, &models.Session{UserID: row.ID, UserAgent: userAgent})
		return err
	})
	if err != nil {
		return domain.User{}, "", err
	}
	return row.User(), token, nil
}

// ImportJellyfinUser creates the Magpie user of a Jellyfin account before their first sign-in.
func (s *IdentityService) ImportJellyfinUser(ctx context.Context, id string) (domain.User, error) {
	if err := s.requireJellyfinAllowed(ctx); err != nil {
		return domain.User{}, err
	}
	account, err := s.server.User(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	if account.IsDisabled {
		return domain.User{}, ErrJellyfinUserDisabled
	}
	var row models.UserRow
	err = s.db.Write(ctx, func(ctx context.Context) error {
		row, err = s.jellyfinUser(ctx, account)
		return err
	})
	return row.User(), err
}

// jellyfinUser finds the Magpie user of a Jellyfin account, or creates one.
func (s *IdentityService) jellyfinUser(ctx context.Context, account clients.JellyfinUser) (models.UserRow, error) {
	row, err := s.users.UserByJellyfinID(ctx, account.ID)
	if errors.Is(err, apperr.ErrNotFound) {
		return s.createJellyfinUser(ctx, account)
	}
	return row, err
}

func (s *IdentityService) createJellyfinUser(ctx context.Context, account clients.JellyfinUser) (models.UserRow, error) {
	defaults, err := defaultsKey.Get(ctx, s.settings)
	if err != nil {
		return models.UserRow{}, err
	}
	username := account.Name
	taken, err := s.users.UsernameTaken(ctx, username)
	if err != nil {
		return models.UserRow{}, err
	}
	if taken {
		username = fmt.Sprintf(takenUsernameShape, account.Name, account.ID)
	}
	jellyfinID := account.ID
	row := repositories.RowFromUser(domain.User{
		ID:             domain.NewID[domain.UserID](),
		Username:       username,
		DisplayName:    account.Name,
		Role:           domain.RoleRequester,
		Permissions:    defaults,
		JellyfinUserID: &jellyfinID,
	})
	row.CreatedAt = s.clock.Now()
	if err := s.users.InsertUser(ctx, row); err != nil {
		return models.UserRow{}, err
	}
	return row, s.events.Publish(ctx, events.UserCreated{User: row.ID, Role: row.Role, Source: events.UserSourceJellyfin})
}

func (s *IdentityService) jellyfinAllowed(ctx context.Context) (bool, error) {
	signIn, err := signInSettingsKey.Get(ctx, s.settings)
	return signIn.AllowJellyfin, err
}

func (s *IdentityService) requireJellyfinAllowed(ctx context.Context) error {
	allowed, err := s.jellyfinAllowed(ctx)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrJellyfinSignInOff
	}
	return nil
}
