package controllers

import (
	"encoding/hex"
	"net/http"
	"strconv"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset/web"
)

const (
	// seerrUserHeader has the number of the user that an API key acts for. It is in the form that http.Header uses.
	seerrUserHeader = "X-Api-User"
	// seerrJellyfinUsers is in the place of a user's number when the client asks with a Jellyfin ID.
	seerrJellyfinUsers = "jellyfin"

	jellyfinIDBytes = 16
)

var errSeerrNotFound = dtos.SeerrError{Status: http.StatusNotFound, Message: "Not found."}

// principal is the user of the session, the owner of the API key, or the user that the key of an admin acts for.
func (c *SeerrController) principal(r *http.Request) (domain.Principal, error) {
	key := r.Header.Get(domain.APIKeyHeader)
	if key == "" {
		return c.identity.Authenticate(r.Context(), web.Token(r, seerrCookie))
	}
	owner, err := c.identity.AuthenticateKey(r.Context(), key)
	number, actsForUser := r.Header[seerrUserHeader]
	if err != nil || !actsForUser {
		return owner, err
	}
	id, err := strconv.ParseInt(number[0], 10, 64)
	if err != nil || !owner.Admin {
		return domain.Principal{}, errSeerrSignedOut
	}
	return c.service.PrincipalOf(r.Context(), id)
}

func (c *SeerrController) adminOnly(handle seerrViewerHandler) seerrViewerHandler {
	return func(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
		if !viewer.IsAdmin() {
			return 0, nil, errSeerrSignedOut
		}
		return handle(r, viewer)
	}
}

func (c *SeerrController) jellyfinSettings(r *http.Request, _ services.SeerrViewer) (int, any, error) {
	settings, err := c.service.JellyfinSettings(r.Context())
	return http.StatusOK, settings, err
}

// aboutUser is one route, because the router refuses /user/{id}/requests next to /user/jellyfin/{id}.
func (c *SeerrController) aboutUser(r *http.Request, viewer services.SeerrViewer) (int, any, error) {
	switch part := r.PathValue("part"); {
	case r.PathValue("id") == seerrJellyfinUsers:
		return c.adminOnly(c.jellyfinUser)(r, viewer)
	case part == "requests":
		return c.userRequests(r, viewer)
	case part == "quota":
		return c.quota(r, viewer)
	default:
		return 0, nil, errSeerrNotFound
	}
}

func (c *SeerrController) jellyfinUser(r *http.Request, _ services.SeerrViewer) (int, any, error) {
	id := r.PathValue("part")
	if !isJellyfinID(id) {
		return 0, nil, errSeerrInvalid
	}
	user, err := c.service.UserByJellyfinID(r.Context(), id)
	return http.StatusOK, user, err
}

func (c *SeerrController) importUsers(r *http.Request, _ services.SeerrViewer) (int, any, error) {
	in, err := seerrBody[dtos.SeerrImportRequest](r)
	if err != nil {
		return 0, nil, err
	}
	imported := make([]dtos.SeerrUser, 0, len(in.JellyfinUserIDs))
	for _, id := range in.JellyfinUserIDs {
		if !isJellyfinID(id) {
			return 0, nil, errSeerrInvalid
		}
		user, err := c.identity.ImportJellyfinUser(r.Context(), id)
		if err != nil {
			return 0, nil, err
		}
		imported = append(imported, services.SeerrViewer{User: user}.Profile())
	}
	return http.StatusCreated, imported, nil
}

func isJellyfinID(id string) bool {
	raw, err := hex.DecodeString(id)
	return err == nil && len(raw) == jellyfinIDBytes
}
