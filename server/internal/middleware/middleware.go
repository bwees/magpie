package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"magpie/internal/domain"
	"magpie/internal/services"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var errSetupRequired = apperr.New(apperr.KindConflict, "setup_required", "create the local admin first")

// beforeSetup are the paths that work without an admin, each with the paths below it. The transcode agents
// have their own secret, and a Seerr client reads from its settings that the setup is not complete.
var beforeSetup = []string{
	"/api/identity/setup/admin",
	"/api/openapi.json",
	"/api/transcode/agents/ws",
	"/api/transcode/agents/jobs",
	"/api/v1/settings/public",
}

var apiKey = web.Scheme{Name: "apiKey", Security: web.Security{Type: "apiKey", In: "header", Name: domain.APIKeyHeader}}

// SignIn finds the user of a request from the API key or the session cookie.
type SignIn struct {
	service *services.IdentityService
}

func NewSignIn(service *services.IdentityService) *SignIn { return &SignIn{service: service} }

func (s *SignIn) RegisterInputs(in *web.Inputs) {
	in.SignIn(s.user, web.Cookie(domain.SessionCookie), apiKey)
}

func (s *SignIn) user(ctx context.Context, r *http.Request) (domain.Principal, error) {
	if key := r.Header.Get(domain.APIKeyHeader); key != "" {
		return s.service.AuthenticateKey(ctx, key)
	}
	return s.service.Authenticate(ctx, web.Token(r, domain.SessionCookie))
}

// SetupGate refuses the API until an admin exists.
type SetupGate struct {
	service *services.IdentityService
}

func NewSetupGate(service *services.IdentityService) *SetupGate { return &SetupGate{service: service} }

func (g *SetupGate) RegisterMiddleware(m *web.Middleware) { m.Use(g.requireAdmin) }

func (g *SetupGate) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if needsAdmin(r.URL.Path) {
			required, err := g.service.SetupRequired(r.Context())
			if err == nil && required {
				err = errSetupRequired
			}
			if err != nil {
				web.WriteError(w, r, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func needsAdmin(path string) bool {
	return strings.HasPrefix(path, domain.ApiPrefix) && !slices.ContainsFunc(beforeSetup, func(open string) bool {
		return path == open || strings.HasPrefix(path, open+"/")
	})
}
