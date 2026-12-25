package flows_test

import (
	"net/http"
	"testing"

	"magpie/internal/identity"
	identityapi "magpie/internal/identity/api"
	identityfakes "magpie/internal/identity/fakes"

	"github.com/bwees/gusset/gussettest"
)

const (
	jellyfinSignInPath = "/api/identity/login/jellyfin"
	usersPath          = "/api/identity/users"
	requesterName      = "alice"
	requesterPassword  = "alice jellyfin password"
)

// signIn signs a Jellyfin user in on a new browser.
func (h *harness) signIn(name, password string) (*gussettest.Client, identity.MeResponse) {
	h.t.Helper()
	browser := h.browser()
	return browser, h.send[identity.MeResponse](browser, http.StatusOK, http.MethodPost, jellyfinSignInPath, identity.CredentialsRequest{Username: name, Password: password})
}

func TestJellyfinRequesterSignsInAndIsDisabledByTheAdmin(t *testing.T) {
	jellyfin := identityfakes.NewJellyfinAuth()
	jellyfin.AddUser(identity.JellyfinUser{ID: "jf-alice", Name: requesterName, IsAdministrator: true}, requesterPassword)
	h := boot(t, jellyfin)
	h.signInAsAdmin()

	alice, me := h.signIn(requesterName, requesterPassword)
	if me.Role != identityapi.RoleRequester {
		t.Errorf("Jellyfin administrator signed in as %s, want %s", me.Role, identityapi.RoleRequester)
	}
	h.send[identity.MeResponse](alice, http.StatusOK, http.MethodGet, mePath, nil)
	alice.Fails("permission_missing", http.MethodGet, connectionsPath, nil)

	disabled := true
	h.send[identity.UserResponse](h.admin, http.StatusOK, http.MethodPatch, usersPath+"/"+string(me.ID), identity.UpdateUserRequest{UserChange: identity.UserChange{Disabled: &disabled}})
	alice.Fails("unauthorized", http.MethodGet, mePath, nil)
}
