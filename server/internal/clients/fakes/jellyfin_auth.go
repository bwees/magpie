package fakes

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
)

const (
	JellyfinAuthAuthenticateByName           scripted.Method = "JellyfinAuth.AuthenticateByName"
	JellyfinAuthQuickConnectEnabled          scripted.Method = "JellyfinAuth.QuickConnectEnabled"
	JellyfinAuthQuickConnectInitiate         scripted.Method = "JellyfinAuth.QuickConnectInitiate"
	JellyfinAuthQuickConnectPoll             scripted.Method = "JellyfinAuth.QuickConnectPoll"
	JellyfinAuthAuthenticateWithQuickConnect scripted.Method = "JellyfinAuth.AuthenticateWithQuickConnect"

	quickConnectCodeSpace = 1_000_000
	quickConnectCodeShape = "%06d"
)

type jellyfinAccount struct {
	user     clients.JellyfinUser
	password string
}

// quickConnectExpiry is later than the time of a test. ExpireQuickConnect ends a session.
var quickConnectExpiry = time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC)

type quickConnectSession struct {
	code     string
	approved *clients.JellyfinUser
}

type quickConnectSecret string

// JellyfinAuth holds Jellyfin accounts and Quick Connect sessions in memory.
type JellyfinAuth struct {
	scripted.Script

	mu           sync.Mutex
	enabled      bool
	accounts     map[string]jellyfinAccount
	quickConnect map[string]*quickConnectSession
}

var (
	_ clients.JellyfinAuth   = (*JellyfinAuth)(nil)
	_ clients.JellyfinServer = (*JellyfinAuth)(nil)
)

// JellyfinServerID is the ID of the fake Jellyfin.
const JellyfinServerID = "5d1c0a7e9b3f4826a1d2c3b4e5f60718"

// NewJellyfinAuth starts with no accounts and Quick Connect enabled.
func NewJellyfinAuth() *JellyfinAuth {
	return &JellyfinAuth{
		enabled:      true,
		accounts:     map[string]jellyfinAccount{},
		quickConnect: map[string]*quickConnectSession{},
	}
}

// AddUser registers an account that AuthenticateByName accepts with password.
func (f *JellyfinAuth) AddUser(u clients.JellyfinUser, password string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts[strings.ToLower(u.Name)] = jellyfinAccount{user: u, password: password}
}

func (f *JellyfinAuth) SetQuickConnectEnabled(enabled bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = enabled
}

// ApproveQuickConnect signs the account with username in on the session behind secret.
func (f *JellyfinAuth) ApproveQuickConnect(secret, username string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	session, err := f.session(secret)
	if err != nil {
		return err
	}
	account, ok := f.accounts[strings.ToLower(username)]
	if !ok {
		return clients.ErrInvalidCredentials
	}
	session.approved = &account.user
	return nil
}

// SecretForCode finds the secret behind the code a user would type into Jellyfin, or "" if none matches.
func (f *JellyfinAuth) SecretForCode(code string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for secret, session := range f.quickConnect {
		if session.code == code {
			return secret
		}
	}
	return ""
}

// ExpireQuickConnect makes Jellyfin forget secret.
func (f *JellyfinAuth) ExpireQuickConnect(secret string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.quickConnect, secret)
}

func (f *JellyfinAuth) AuthenticateByName(ctx context.Context, username, password string) (clients.JellyfinUser, error) {
	if err := f.Enter(ctx, JellyfinAuthAuthenticateByName); err != nil {
		return clients.JellyfinUser{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	account, ok := f.accounts[strings.ToLower(username)]
	if !ok || account.password != password {
		return clients.JellyfinUser{}, clients.ErrInvalidCredentials
	}
	return account.user, nil
}

func (f *JellyfinAuth) ServerID(context.Context) (string, error) { return JellyfinServerID, nil }

func (f *JellyfinAuth) User(_ context.Context, id string) (clients.JellyfinUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, account := range f.accounts {
		if account.user.ID == id {
			return account.user, nil
		}
	}
	return clients.JellyfinUser{}, clients.ErrIdentityJellyfinUnavailable
}

func (f *JellyfinAuth) QuickConnectEnabled(ctx context.Context) (bool, error) {
	if err := f.Enter(ctx, JellyfinAuthQuickConnectEnabled); err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enabled, nil
}

func (f *JellyfinAuth) QuickConnectInitiate(ctx context.Context) (clients.QuickConnect, error) {
	if err := f.Enter(ctx, JellyfinAuthQuickConnectInitiate); err != nil {
		return clients.QuickConnect{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	qc := clients.QuickConnect{
		Code:      fmt.Sprintf(quickConnectCodeShape, rand.IntN(quickConnectCodeSpace)),
		Secret:    string(domain.NewID[quickConnectSecret]()),
		ExpiresAt: quickConnectExpiry,
	}
	f.quickConnect[qc.Secret] = &quickConnectSession{code: qc.Code}
	return qc, nil
}

func (f *JellyfinAuth) QuickConnectPoll(ctx context.Context, secret string) (bool, error) {
	if err := f.Enter(ctx, JellyfinAuthQuickConnectPoll); err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	session, err := f.session(secret)
	if err != nil {
		return false, err
	}
	return session.approved != nil, nil
}

func (f *JellyfinAuth) AuthenticateWithQuickConnect(ctx context.Context, secret string) (clients.JellyfinUser, error) {
	if err := f.Enter(ctx, JellyfinAuthAuthenticateWithQuickConnect); err != nil {
		return clients.JellyfinUser{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	session, err := f.session(secret)
	if err != nil {
		return clients.JellyfinUser{}, err
	}
	if session.approved == nil {
		return clients.JellyfinUser{}, clients.ErrInvalidCredentials
	}
	return *session.approved, nil
}

func (f *JellyfinAuth) session(secret string) (*quickConnectSession, error) {
	session, ok := f.quickConnect[secret]
	if !ok {
		return nil, clients.ErrExpired
	}
	return session, nil
}
