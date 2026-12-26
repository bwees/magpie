package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/services"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

var (
	errSetupRequired = apperr.New(apperr.KindConflict, "setup_required", "create the local admin first")
	errDisabled      = apperr.Unauthorized("sign in first")
)

// beforeSetup are the paths that work without an admin, each with the paths below it. The transcode agents
// have their own secret.
var beforeSetup = []string{
	"/api/identity/setup/admin",
	"/api/openapi.json",
	"/api/transcode/agents/ws",
	"/api/transcode/agents/jobs",
}

// SignIn finds the user of a request from the session cookie.
type SignIn struct {
	sessions *session.Sessions[models.Session]
}

func NewSignIn(sessions *session.Sessions[models.Session]) *SignIn {
	return &SignIn{sessions: sessions}
}

func (s *SignIn) RegisterInputs(in *web.Inputs) { in.SignIn(s.user, web.Cookie(domain.SessionCookie)) }

func (s *SignIn) user(ctx context.Context, r *http.Request) (domain.Principal, error) {
	found, err := s.sessions.Find(ctx, web.Token(r, domain.SessionCookie))
	if err != nil {
		return domain.Principal{}, err
	}
	if found.User.Disabled {
		return domain.Principal{}, errDisabled
	}
	user := found.User.User()
	return domain.Principal{User: user.ID, Session: found.TokenHash, Admin: user.IsAdmin(), Permissions: user.Permissions}, nil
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
