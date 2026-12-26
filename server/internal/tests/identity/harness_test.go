package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"magpie/internal/app"
	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/config"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/middleware"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/services"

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

// env runs the identity services with gusset's sessions, and with a fake Jellyfin.
type env struct {
	t        *testing.T
	app      *gussettest.App
	db       *database.DB
	repo     *repositories.UserRepository
	jellyfin *fakes.JellyfinAuth
	filter   *fakes.JellyfinFilter
	checker  *fakes.ConnectionChecker
	browser  *gussettest.Client
	admin    *http.Cookie
}

// newEnv is the application after the first-run setup.
func newEnv(t *testing.T) *env {
	t.Helper()
	e := newEnvWithoutAdmin(t, t.TempDir())
	rec := e.do(http.MethodPost, pathSetup, dtos.CredentialsRequest{Username: adminUsername, Password: adminPassword}, nil)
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
	}
	build := func(c config.Config) gusset.App {
		return gusset.App{Modules: []gusset.Module{web.Module(c.Web), session.Module[models.Session](c.Session), app.Storage, {Name: "test", Layers: gusset.Layers{"test": {
			services.NewBase, services.NewIdentityService, services.NewSetupService, controllers.NewIdentityController,
			middleware.NewSignIn, middleware.NewSetupGate, fakes.NewTMDB,
			apptest.Value(e.jellyfin), apptest.Value(e.filter), apptest.Value(e.checker),
			providers.NewFileGate, func(base *services.Base, gate *providers.FileGate) *controllers.LiveController {
				return controllers.NewLiveController(services.NewRequestService(base, nil), gate)
			},
		}}}}}
	}
	e.app = gussettest.New(t, build, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		c.DataDir, c.AgentSecret = dataDir, apptest.AgentSecret
	}})
	e.db, e.repo = e.app.Get[*database.DB](), e.app.Get[*repositories.UserRepository]()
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
	return e.do(http.MethodPost, pathLoginLocal, dtos.CredentialsRequest{Username: adminUsername, Password: password}, nil)
}

// signInJellyfin signs in through the Jellyfin form and returns the session cookie.
func (e *env) signInJellyfin(username, password string) *http.Cookie {
	e.t.Helper()
	rec := e.do(http.MethodPost, pathLoginJellyfin, dtos.CredentialsRequest{Username: username, Password: password}, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("Jellyfin sign-in as %s = %d: %s", username, rec.Code, rec.Body)
	}
	return sessionCookie(e.t, rec)
}

func (e *env) userByJellyfinID(jellyfinID string) domain.User {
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
	return domain.User{}
}

func (e *env) rowCount(table string) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Conn(context.Background()).Table(table).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) userCreated() []events.UserCreated { return e.app.Events[events.UserCreated]() }

func (e *env) patchUser(id domain.UserID, change domain.UserChange, cookie *http.Cookie) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPatch, pathUsers+"/{id}", dtos.UpdateUserRequest{ID: id, UserChange: change}, cookie)
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == domain.SessionCookie {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", domain.SessionCookie, rec.Result().Header)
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

func (e *env) startQuickConnect() dtos.QuickConnectStartResponse {
	e.t.Helper()
	rec := e.do(http.MethodPost, pathQuickConnect, nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("start Quick Connect = %d: %s", rec.Code, rec.Body)
	}
	return decode[dtos.QuickConnectStartResponse](e.t, rec)
}

func (e *env) lastLogin(jellyfinID string) time.Time {
	e.t.Helper()
	var values []time.Time
	err := e.db.Conn(context.Background()).Table(identityUsersTable).
		Where("jellyfin_user_id = ?", jellyfinID).Pluck("last_login_at", &values).Error
	if err != nil || len(values) != 1 {
		e.t.Fatalf("last_login_at = %v, %v", values, err)
	}
	return values[0]
}

func (e *env) setOnlyOwnTitles(on bool, cookie *http.Cookie) dtos.MeResponse {
	e.t.Helper()
	rec := e.do(http.MethodPut, pathPreferences, dtos.PreferencesRequest{OnlyOwnTitles: on}, cookie)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("preferences = %d: %s", rec.Code, rec.Body)
	}
	var me dtos.MeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		e.t.Fatal(err)
	}
	return me
}

func (e *env) storedSession(token string) *models.Session {
	e.t.Helper()
	sum := sha256.Sum256([]byte(token))
	stored, err := e.app.Get[*repositories.SessionRepository]().ByTokenHash(context.Background(), hex.EncodeToString(sum[:]))
	if err != nil {
		e.t.Fatalf("session row: %v", err)
	}
	return stored
}

// holdWriter keeps a write transaction open until release is called or the test ends.
func (e *env) holdWriter() (release func()) {
	e.t.Helper()
	held := make(chan struct{})
	released := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- e.db.Write(context.Background(), func(context.Context) error {
			close(held)
			<-released
			return nil
		})
	}()
	<-held
	release = sync.OnceFunc(func() {
		close(released)
		if err := <-done; err != nil {
			e.t.Errorf("held write: %v", err)
		}
	})
	e.t.Cleanup(release)
	return release
}

func (e *env) setStep(step domain.SetupStep, outcome domain.StepOutcome) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPut, pathSetupProgress+"/steps/"+string(step), dtos.SetupStepRequest{Outcome: outcome}, e.admin)
}

func (e *env) localAdmin() domain.User {
	e.t.Helper()
	admins, err := e.repo.Admins(context.Background())
	if err != nil || len(admins) != 1 {
		e.t.Fatalf("admins = %+v, %v", admins, err)
	}
	return admins[0]
}

// requester signs a Jellyfin user in and returns their Magpie user and session.
func (e *env) requester(u clients.JellyfinUser, password string) (domain.User, *http.Cookie) {
	e.t.Helper()
	e.jellyfin.AddUser(u, password)
	cookie := e.signInJellyfin(u.Name, password)
	return e.userByJellyfinID(u.ID), cookie
}

func (e *env) listUsers() []dtos.UserResponse {
	e.t.Helper()
	rec := e.do(http.MethodGet, pathUsers, nil, e.admin)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("list users = %d: %s", rec.Code, rec.Body)
	}
	return decode[[]dtos.UserResponse](e.t, rec)
}

func (e *env) sessionsOf(id domain.UserID) int64 {
	e.t.Helper()
	var n int64
	if err := e.db.Conn(context.Background()).Table(identitySessionTable).Where("user_id = ?", id).Count(&n).Error; err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) addRootFolder() {
	e.t.Helper()
	err := e.db.Write(context.Background(), func(ctx context.Context) error {
		return repositories.InsertRootFolder(e.db.Conn(ctx), domain.RootFolder{ID: "movies", Kind: domain.MediaKindMovie, Path: "/movies"}, e.app.Now())
	})
	if err != nil {
		e.t.Fatal(err)
	}
}
