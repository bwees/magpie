package identity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/identity"
	"magpie/internal/identity/api"
	"magpie/internal/identity/fakes"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/config"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

const (
	adminUsername = "admin"
	adminPassword = "correct horse battery"

	pathSetup            = "/api/identity/setup/admin"
	pathLoginLocal       = "/api/identity/login/local"
	pathLoginJellyfin    = "/api/identity/login/jellyfin"
	pathLoginMethods     = "/api/identity/login/methods"
	pathQuickConnect     = "/api/identity/login/quick-connect"
	pathMe               = "/api/identity/me"
	pathUsers            = "/api/identity/users"
	pathDefaults         = "/api/identity/defaults"
	pathSignInSettings   = "/api/identity/sign-in-settings"
	contentTypeHeader    = "Content-Type"
	jsonContentType      = "application/json"
	urlPathSeparator     = "/"
	identityUsersTable   = "identity_users"
	identitySessionTable = "identity_sessions"
)

// env runs the module of Identity with gusset's sessions, and with a fake Jellyfin.
type env struct {
	t        *testing.T
	app      *gussettest.App
	db       *db.DB
	repo     *identity.Repository
	jellyfin *fakes.JellyfinAuth
	filter   *fakes.JellyfinFilter
	checker  *fakes.ConnectionChecker
	folders  *fakes.RootFolders
	browser  *gussettest.Client
	admin    *http.Cookie
}

// newEnv is the application after the first-run setup.
func newEnv(t *testing.T) *env {
	t.Helper()
	e := newEnvWithoutAdmin(t, t.TempDir())
	rec := e.do(http.MethodPost, pathSetup, identity.CredentialsRequest{Username: adminUsername, Password: adminPassword}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body)
	}
	e.admin = sessionCookie(t, rec)
	return e
}

func newEnvWithoutAdmin(t *testing.T, dataDir string) *env {
	t.Helper()
	e := &env{
		t:        t,
		jellyfin: fakes.NewJellyfinAuth(),
		filter:   fakes.NewJellyfinFilter(),
		checker:  fakes.NewConnectionChecker(),
		folders:  fakes.NewRootFolders(),
	}
	build := func(c config.Config) gusset.App {
		return gusset.App{Modules: []gusset.Module{web.Module(c.Web), session.Module[identity.Session](c.Session), identity.Module, {Name: "test", Layers: gusset.Layers{"test": {
			db.OpenWriter, apptest.Value([]db.MigrationSet{db.PlatformMigrations(), identity.Migrations()}), db.New, settings.NewStore,
			apptest.Value(e.jellyfin), apptest.Value(e.filter), apptest.Value(e.checker), apptest.Value(e.folders),
		}}}}}
	}
	e.app = gussettest.New(t, build, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		c.DataDir, c.AgentSecret = dataDir, apptest.AgentSecret
	}})
	e.db, e.repo = e.app.Get[*db.DB](), e.app.Get[*identity.Repository]()
	e.browser = e.app.Visitor().Root()
	return e
}

// do sends each request from the same address, with only this cookie.
func (e *env) do(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	e.t.Helper()
	return do(e.browser, method, path, body, cookie)
}

func do(from *gussettest.Client, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	header := ""
	if cookie != nil {
		header = cookie.Name + "=" + cookie.Value
	}
	return from.With("Cookie", header).Do(method, path, body)
}

func (e *env) signInLocal(password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, pathLoginLocal, identity.CredentialsRequest{Username: adminUsername, Password: password}, nil)
}

// signInJellyfin signs in through the Jellyfin form and returns the session cookie.
func (e *env) signInJellyfin(username, password string) *http.Cookie {
	e.t.Helper()
	rec := e.do(http.MethodPost, pathLoginJellyfin, identity.CredentialsRequest{Username: username, Password: password}, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("Jellyfin sign-in as %s = %d: %s", username, rec.Code, rec.Body)
	}
	return sessionCookie(e.t, rec)
}

func (e *env) userByJellyfinID(jellyfinID string) api.User {
	e.t.Helper()
	users, err := e.repo.All(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	for _, u := range users {
		if u.JellyfinUserID != nil && *u.JellyfinUserID == jellyfinID {
			return u
		}
	}
	e.t.Fatalf("no user for Jellyfin ID %s in %+v", jellyfinID, users)
	return api.User{}
}

func (e *env) rowCount(table string) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Conn(context.Background()).Table(table).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) userCreated() []api.UserCreated { return e.app.Events[api.UserCreated]() }

func (e *env) patchUser(id domain.UserID, change identity.UserChange, cookie *http.Cookie) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPatch, pathUsers+"/{id}", identity.UpdateUserRequest{ID: id, UserChange: change}, cookie)
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == identity.SessionCookie {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", identity.SessionCookie, rec.Result().Header)
	return nil
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode %T: %v (%d)", v, err, rec.Code)
	}
	return v
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return apptest.Problem(t, rec).Code
}

func ptr[T any](v T) *T { return &v }
