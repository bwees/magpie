// Package apptest starts a small application for the tests of one context: its real services, routes, handlers
// and tables, with fakes for the rest.
package apptest

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/platform/config"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/web"
)

// AgentSecret is the shared secret of the application in a test.
const AgentSecret = "agent-secret-for-tests-0123456789"

// App is a running application. It is an http.Handler, and the user of a request comes from WithPrincipal.
type App struct {
	*gussettest.App
}

// New starts an application with these tables and constructors. The database, the settings and the sign-in are
// there already.
func New(t testing.TB, migrations []db.MigrationSet, constructors ...any) *App {
	t.Helper()
	build := func(c config.Config) gusset.App {
		return gusset.App{Modules: []gusset.Module{web.Module(c.Web), {Name: "magpie", Layers: gusset.Layers{
			"test": append([]any{
				db.OpenWriter,
				Value(append([]db.MigrationSet{db.PlatformMigrations()}, migrations...)),
				db.New, settings.NewStore, func() *signIn { return &signIn{} },
			}, constructors...),
		}}}}
	}
	return &App{gussettest.New(t, build, gussettest.Options[config.Config]{Config: Configure(t)})}
}

// Configure gives the application a new data dir.
func Configure(t testing.TB) func(*config.Config) {
	return func(c *config.Config) { c.DataDir, c.AgentSecret = t.TempDir(), AgentSecret }
}

// Value is a constructor for a value that the test already has, such as a fake.
func Value[T any](v T) func() T { return func() T { return v } }

func (a *App) DB() *db.DB { return a.Get[*db.DB]() }

// As is a client that is signed in as the user. It sends an input struct as its tags say, and a path is complete.
func (a *App) As(user domain.Principal) *gussettest.Client {
	return a.Visitor().Root().With(principalHeader, encode(user))
}

// ServeHTTP is for a request that a test makes itself. Its answer is complete, so it is not for a WebSocket.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	client := a.Visitor().Root()
	if user, ok := r.Context().Value(principalKey{}).(domain.Principal); ok {
		client = a.As(user)
	}
	answer := client.Send(r)
	maps.Copy(w.Header(), answer.Header())
	w.WriteHeader(answer.Code)
	_, _ = w.Write(answer.Body.Bytes())
}

func encode(user domain.Principal) string {
	encoded, err := json.Marshal(user)
	if err != nil {
		panic(err) // the struct has only text and bools
	}
	return string(encoded)
}

type principalKey struct{}

const principalHeader = "X-Test-Principal"

// WithPrincipal signs the user in for a request with this ctx.
func WithPrincipal(ctx context.Context, p domain.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

type signIn struct{}

func (s *signIn) RegisterInputs(in *web.Inputs) { in.SignIn(s.user) }

func (s *signIn) user(_ context.Context, r *http.Request) (p domain.Principal, err error) {
	header := r.Header.Get(principalHeader)
	if header == "" {
		return p, apperr.Unauthorized("sign in first")
	}
	return p, json.NewDecoder(strings.NewReader(header)).Decode(&p)
}

// Deliver publishes an event in a transaction, as a service does, and waits for the jobs that it causes.
func (a *App) Deliver(t testing.TB, event any) {
	t.Helper()
	err := a.DB().Write(context.Background(), func(ctx context.Context) error { return a.Get[*gusset.Events]().Publish(ctx, event) })
	if err != nil {
		t.Fatalf("%T: %v", event, err)
	}
	a.Settle()
}

// Problem reads the error of a response.
func Problem(t testing.TB, rec *httptest.ResponseRecorder) (p web.Problem) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("the response %d is not a problem: %s", rec.Code, rec.Body)
	}
	return p
}
