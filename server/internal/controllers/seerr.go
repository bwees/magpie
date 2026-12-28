package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

const (
	seerrRoot = "/api/v1"

	// seerrCookie is the name of Seerr's session cookie. Some clients keep no other cookie.
	seerrCookie = "connect.sid"

	seerrTitle       = "Magpie"
	seerrDefaultTake = 10
	seerrMaxBody     = 1 << 20
	seerrTimeout     = 30 * time.Second
)

var (
	errSeerrSignedOut     = dtos.SeerrError{Status: http.StatusForbidden, Reason: "You do not have permission to access this endpoint"}
	errSeerrSignInOff     = dtos.SeerrError{Status: http.StatusInternalServerError, Reason: "Jellyfin login is disabled"}
	errSeerrNotApproved   = dtos.SeerrError{Status: http.StatusNotFound, Message: "Quick Connect code is not approved"}
	errSeerrNoSeasonsLeft = dtos.SeerrError{Status: http.StatusAccepted, Message: "No seasons available to request"}
	errSeerrInvalid       = dtos.SeerrError{Status: http.StatusBadRequest, Message: "Invalid request."}
)

// SeerrController answers the part of the Seerr API that Jellyfin apps use to browse and request titles.
// Spec: docs/spec/13-seerr-api.md.
type SeerrController struct {
	service  *services.SeerrService
	identity *services.IdentityService
	requests *services.RequestService
	sessions *session.Sessions[models.Session]
}

func NewSeerrController(s *services.SeerrService, identity *services.IdentityService, requests *services.RequestService, sessions *session.Sessions[models.Session]) *SeerrController {
	return &SeerrController{service: s, identity: identity, requests: requests, sessions: sessions}
}

// seerrHandler returns the status and the body of its answer.
type seerrHandler func(w http.ResponseWriter, r *http.Request) (int, any, error)

// seerrViewerHandler is a handler for a signed-in user.
type seerrViewerHandler func(r *http.Request, viewer services.SeerrViewer) (int, any, error)

// RegisterRoutes makes every route public for gusset, because a missing session has an answer of its own in Seerr.
func (c *SeerrController) RegisterRoutes(r *web.Router) {
	route := web.Route{Access: web.Public(), MaxBody: seerrMaxBody, Timeout: seerrTimeout}
	for pattern, handle := range map[string]seerrHandler{
		"GET /settings/public":                          c.publicSettings,
		"POST /auth/jellyfin":                           c.signIn,
		"POST /auth/jellyfin/quickconnect/initiate":     c.startQuickConnect,
		"POST /auth/jellyfin/quickconnect/authenticate": c.finishQuickConnect,
		"POST /auth/logout":                             c.signOut,
	} {
		r.Handle(seerrPattern(pattern), handle, route)
	}
	for pattern, handle := range map[string]seerrViewerHandler{
		"GET /auth/me":           c.me,
		"GET /settings/discover": c.sliders,
		"GET /backdrops":         c.backdrops,

		"GET /settings/jellyfin":          c.adminOnly(c.jellyfinSettings),
		"GET /user/{id}/{part}":           c.aboutUser,
		"POST /user/import-from-jellyfin": c.adminOnly(c.importUsers),

		"GET /search":                       c.list(services.SeerrSearch),
		"GET /discover/trending":            c.list(services.SeerrTrendingList),
		"GET /discover/movies":              c.list(services.SeerrPopularMovieList),
		"GET /discover/movies/upcoming":     c.list(services.SeerrUpcomingMovieList),
		"GET /discover/tv":                  c.list(services.SeerrPopularSeriesList),
		"GET /discover/tv/upcoming":         c.list(services.SeerrUpcomingSeriesList),
		"GET /movie/{id}":                   c.title(domain.MediaKindMovie),
		"GET /movie/{id}/recommendations":   c.similar(domain.MediaKindMovie),
		"GET /tv/{id}":                      c.title(domain.MediaKindSeries),
		"GET /tv/{id}/recommendations":      c.similar(domain.MediaKindSeries),
		"GET /collection/{id}":              c.listOf(services.SeerrCollection),
		"GET /person/{id}":                  c.person,
		"GET /person/{id}/combined_credits": c.listOf(services.SeerrCredits),

		"GET /request":               c.listRequests,
		"POST /request":              c.ask,
		"GET /request/count":         c.countRequests,
		"PUT /request/{id}":          c.changeSeasons,
		"DELETE /request/{id}":       c.withdraw,
		"POST /request/{id}/approve": c.decide(c.approve),
		"POST /request/{id}/decline": c.decide(c.decline),
		"POST /request/{id}/retry":   c.decide(c.requests.Retry),
	} {
		r.Handle(seerrPattern(pattern), c.signedIn(handle), route)
	}
}

func seerrPattern(pattern string) string {
	method, path, _ := strings.Cut(pattern, " ")
	return method + " " + seerrRoot + path
}

func (handle seerrHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	status, body, err := handle(w, r)
	if err != nil {
		refusal := seerrRefusal(r, err)
		status, body = refusal.Status, refusal
	}
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.WarnContext(r.Context(), "seerr: writing the answer", "error", err)
	}
}

// seerrRefusal is an error in Seerr's words. Seerr answers 500 when TMDB or Jellyfin does not help it, also for a
// title that does not exist.
func seerrRefusal(r *http.Request, err error) dtos.SeerrError {
	if refusal, ok := errors.AsType[dtos.SeerrError](err); ok {
		return refusal
	}
	if errors.Is(err, services.ErrJellyfinSignInOff) {
		return errSeerrSignInOff
	}
	problem := web.ProblemOf(r.Context(), err)
	if problem.Status >= http.StatusInternalServerError || errors.Is(err, clients.ErrTmdbNotFound) {
		slog.WarnContext(r.Context(), "seerr: request failed", "path", r.URL.Path, "error", err)
		problem.Status = http.StatusInternalServerError
	}
	return dtos.SeerrError{Status: problem.Status, Message: problem.Detail}
}

// seerrStatus gives an expected error the status that Seerr uses for it.
func seerrStatus(r *http.Request, err error, is error, status int) error {
	if !errors.Is(err, is) {
		return err
	}
	return dtos.SeerrError{Status: status, Message: web.ProblemOf(r.Context(), err).Detail}
}

func (c *SeerrController) signedIn(handle seerrViewerHandler) seerrHandler {
	return func(_ http.ResponseWriter, r *http.Request) (int, any, error) {
		viewer, err := c.viewer(r)
		if err != nil {
			return 0, nil, err
		}
		return handle(r, viewer)
	}
}

func (c *SeerrController) viewer(r *http.Request) (services.SeerrViewer, error) {
	principal, err := c.principal(r)
	if errors.Is(err, apperr.ErrUnauthorized) {
		return services.SeerrViewer{}, errSeerrSignedOut
	}
	if err != nil {
		return services.SeerrViewer{}, err
	}
	visible, err := c.requests.List(r.Context(), principal, services.RequestQuery{})
	if err != nil {
		return services.SeerrViewer{}, err
	}
	return c.service.Viewer(r.Context(), principal.User, visible.Items)
}

func (c *SeerrController) publicSettings(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	required, err := c.identity.SetupRequired(r.Context())
	if err != nil {
		return 0, nil, err
	}
	signIn, err := c.identity.SignInSettings(r.Context())
	return http.StatusOK, dtos.SeerrPublicSettings{
		Initialized:            !required,
		ApplicationTitle:       seerrTitle,
		MediaServerType:        dtos.SeerrMediaServerJellyfin,
		MediaServerLogin:       true,
		NewPlexLogin:           signIn.AllowJellyfin,
		PartialRequestsEnabled: true,
		EnableSpecialEpisodes:  true,
	}, err
}

func (c *SeerrController) signIn(w http.ResponseWriter, r *http.Request) (int, any, error) {
	in, err := seerrBody[dtos.SeerrSignInRequest](r)
	if err != nil {
		return 0, nil, err
	}
	user, token, err := c.identity.SignInJellyfin(r.Context(), r.RemoteAddr, in.Username, in.Password, r.UserAgent())
	return c.welcome(w, r, user, token, err)
}

func (c *SeerrController) startQuickConnect(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	start, err := c.identity.StartQuickConnect(r.Context())
	return http.StatusOK, dtos.SeerrQuickConnectCode{Code: start.Code, Secret: start.Handle}, seerrStatus(r, err, services.ErrQuickConnectOff, http.StatusInternalServerError)
}

func (c *SeerrController) finishQuickConnect(w http.ResponseWriter, r *http.Request) (int, any, error) {
	in, err := seerrBody[dtos.SeerrQuickConnectRequest](r)
	if err != nil {
		return 0, nil, err
	}
	user, token, err := c.identity.PollQuickConnect(r.Context(), in.Secret, r.UserAgent())
	if errors.Is(err, services.ErrQuickConnectPending) || errors.Is(err, apperr.ErrGone) {
		return 0, nil, errSeerrNotApproved
	}
	return c.welcome(w, r, user, token, err)
}

// welcome answers a sign-in with the user and the cookie of the new session.
func (c *SeerrController) welcome(w http.ResponseWriter, r *http.Request, user domain.User, token gusset.Secret, err error) (int, any, error) {
	if err != nil {
		return 0, nil, err
	}
	setSeerrCookie(w, r, token.Reveal(), c.sessions.Longest())
	return http.StatusOK, services.SeerrViewer{User: user}.Profile(), nil
}

func (c *SeerrController) signOut(w http.ResponseWriter, r *http.Request) (int, any, error) {
	setSeerrCookie(w, r, "", -time.Second)
	err := c.identity.SignOut(r.Context(), web.Token(r, seerrCookie))
	if errors.Is(err, apperr.ErrUnauthorized) {
		err = nil
	}
	return http.StatusOK, map[string]string{"status": "ok"}, err
}

func setSeerrCookie(w http.ResponseWriter, r *http.Request, token string, lifetime time.Duration) {
	cookie := web.NewCookie(seerrCookie, token, lifetime)
	cookie.Secure = r.URL.Scheme == "https"
	http.SetCookie(w, cookie)
}

func (c *SeerrController) me(_ *http.Request, viewer services.SeerrViewer) (int, any, error) {
	return http.StatusOK, viewer.Profile(), nil
}

func (c *SeerrController) sliders(*http.Request, services.SeerrViewer) (int, any, error) {
	types := []dtos.SeerrSliderType{dtos.SeerrTrending, dtos.SeerrPopularMovies, dtos.SeerrUpcomingMovies, dtos.SeerrPopularTV, dtos.SeerrUpcomingTV}
	sliders := make([]dtos.SeerrSlider, 0, len(types))
	for order, slider := range types {
		sliders = append(sliders, dtos.SeerrSlider{ID: order + 1, Type: slider, Order: order, IsBuiltIn: true, Enabled: true})
	}
	return http.StatusOK, sliders, nil
}

func (c *SeerrController) backdrops(r *http.Request, _ services.SeerrViewer) (int, any, error) {
	files, err := c.service.Backdrops(r.Context())
	return http.StatusOK, files, err
}

func (c *SeerrController) list(list services.SeerrList) seerrViewerHandler {
	return func(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
		titles, err := c.service.List(r.Context(), viewer, list, seerrTMDBQuery(r))
		return http.StatusOK, titles, err
	}
}

func (c *SeerrController) listOf(listFor func(id int64) services.SeerrList) seerrViewerHandler {
	return func(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
		id, err := seerrID(r)
		if err != nil {
			return 0, nil, err
		}
		return c.list(listFor(id))(r, viewer)
	}
}

func (c *SeerrController) similar(kind domain.MediaKind) seerrViewerHandler {
	return c.listOf(func(id int64) services.SeerrList {
		return services.SeerrSimilarTo(services.SeerrTitle{Kind: kind, Tmdb: domain.TmdbID(id)})
	})
}

func (c *SeerrController) title(kind domain.MediaKind) seerrViewerHandler {
	return func(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
		id, err := seerrID(r)
		if err != nil {
			return 0, nil, err
		}
		title, err := c.service.Title(r.Context(), viewer, services.SeerrTitle{Kind: kind, Tmdb: domain.TmdbID(id)}, r.URL.Query().Get("language"))
		return http.StatusOK, title, err
	}
}

func (c *SeerrController) person(r *http.Request, _ services.SeerrViewer) (int, any, error) {
	id, err := seerrID(r)
	if err != nil {
		return 0, nil, err
	}
	person, err := c.service.Person(r.Context(), id, seerrTMDBQuery(r))
	return http.StatusOK, person, err
}

func (c *SeerrController) listRequests(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
	page, err := c.service.Requests(r.Context(), viewer, seerrRequestQuery(r))
	return http.StatusOK, page, err
}

func (c *SeerrController) userRequests(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
	id, err := seerrID(r)
	if err != nil {
		return 0, nil, err
	}
	query := seerrRequestQuery(r)
	query.Requester = id
	page, err := c.service.Requests(r.Context(), viewer, query)
	return http.StatusOK, page, err
}

func (c *SeerrController) countRequests(_ *http.Request, viewer services.SeerrViewer) (int, any, error) {
	return http.StatusOK, viewer.CountRequests(), nil
}

// quota says that nobody has a limit, because Magpie has none.
func (c *SeerrController) quota(*http.Request, services.SeerrViewer) (int, any, error) {
	return http.StatusOK, dtos.SeerrUserQuota{}, nil
}

func (c *SeerrController) ask(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
	in, err := seerrBody[dtos.SeerrNewRequest](r)
	if err != nil {
		return 0, nil, err
	}
	kind, ok := services.SeerrKind(in.MediaType)
	if !ok {
		return 0, nil, errSeerrInvalid
	}
	wanted := services.NewRequest{Kind: kind, Tmdb: in.MediaID, Scope: domain.ScopeMovie}
	if kind == domain.MediaKindSeries {
		wanted.Scope, wanted.Seasons = domain.ScopeSeasons, in.Seasons
	}
	created, err := c.requests.Create(r.Context(), viewer.ID, wanted)
	if errors.Is(err, domain.ErrAlreadyMonitored) && kind == domain.MediaKindSeries {
		return 0, nil, errSeerrNoSeasonsLeft
	}
	if err != nil {
		return 0, nil, err
	}
	request, err := c.service.Request(r.Context(), viewer, created)
	return http.StatusCreated, request, err
}

// changeSeasons finds no request, because Magpie cannot change one. The client then asks for the new seasons in a new
// request.
func (c *SeerrController) changeSeasons(*http.Request, services.SeerrViewer) (int, any, error) {
	return 0, nil, domain.ErrRequestNotFound
}

// withdraw cancels the viewer's own pending request. An admin who removes the request of a different user declines it,
// because only its requester can cancel it.
func (c *SeerrController) withdraw(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
	request, err := seerrRequestOf(r, viewer)
	if err != nil {
		return 0, nil, err
	}
	if viewer.IsAdmin() && request.User != viewer.ID {
		_, err = c.requests.Decline(r.Context(), viewer.ID, request.ID, "")
	} else {
		err = c.requests.Cancel(r.Context(), viewer.ID, request.ID)
	}
	return http.StatusNoContent, nil, seerrStatus(r, err, domain.ErrNotYours, http.StatusUnauthorized)
}

type seerrDecision func(ctx context.Context, admin domain.UserID, id domain.RequestID) (services.RequestView, error)

func (c *SeerrController) approve(ctx context.Context, admin domain.UserID, id domain.RequestID) (services.RequestView, error) {
	return c.requests.Approve(ctx, admin, id, nil)
}

func (c *SeerrController) decline(ctx context.Context, admin domain.UserID, id domain.RequestID) (services.RequestView, error) {
	return c.requests.Decline(ctx, admin, id, "")
}

func (c *SeerrController) decide(decision seerrDecision) seerrViewerHandler {
	return c.adminOnly(func(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
		request, err := seerrRequestOf(r, viewer)
		if err != nil {
			return 0, nil, err
		}
		decided, err := decision(r.Context(), viewer.ID, request.ID)
		if err != nil {
			return 0, nil, err
		}
		answer, err := c.service.Request(r.Context(), viewer, decided)
		return http.StatusOK, answer, err
	})
}

func seerrRequestOf(r *http.Request, viewer services.SeerrViewer) (services.RequestView, error) {
	id, err := seerrID(r)
	if err != nil {
		return services.RequestView{}, err
	}
	return viewer.Request(id)
}

func seerrID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errSeerrInvalid
	}
	return id, nil
}

func seerrBody[T any](r *http.Request) (T, error) {
	var body T
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return body, errSeerrInvalid
	}
	return body, nil
}

func seerrRequestQuery(r *http.Request) services.SeerrRequestQuery {
	values := r.URL.Query()
	query := services.SeerrRequestQuery{Take: seerrDefaultTake, PendingOnly: values.Get("filter") == "pending"}
	if take, err := strconv.Atoi(values.Get("take")); err == nil && take > 0 {
		query.Take = take
	}
	if skip, err := strconv.Atoi(values.Get("skip")); err == nil && skip > 0 {
		query.Skip = skip
	}
	return query
}

// seerrTMDBQuery keeps the parameters that mean the same to Seerr and TMDB.
func seerrTMDBQuery(r *http.Request) url.Values {
	kept := url.Values{}
	for _, name := range []string{"query", "page", "language"} {
		if value := r.URL.Query().Get(name); value != "" {
			kept.Set(name, value)
		}
	}
	return kept
}
