package flows_test

import (
	"net/http"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"

	"github.com/bwees/gusset/gussettest"
)

const (
	jellyfinSignInPath = "/api/identity/login/jellyfin"
	usersPath          = "/api/identity/users"
	requesterName      = "alice"
	requesterPassword  = "alice jellyfin password"
)

// signIn signs a Jellyfin user in on a new browser.
func (h *harness) signIn(name, password string) (*gussettest.Client, dtos.MeResponse) {
	h.t.Helper()
	browser := h.browser()
	return browser, h.send[dtos.MeResponse](browser, http.StatusOK, http.MethodPost, jellyfinSignInPath, dtos.CredentialsRequest{Username: name, Password: password})
}

func TestJellyfinRequesterSignsInAndIsDisabledByTheAdmin(t *testing.T) {
	jellyfin := fakes.NewJellyfinAuth()
	jellyfin.AddUser(clients.JellyfinUser{ID: "jf-alice", Name: requesterName, IsAdministrator: true}, requesterPassword)
	h := boot(t, jellyfin)
	h.signInAsAdmin()

	alice, me := h.signIn(requesterName, requesterPassword)
	if me.Role != domain.RoleRequester {
		t.Errorf("Jellyfin administrator signed in as %s, want %s", me.Role, domain.RoleRequester)
	}
	h.send[dtos.MeResponse](alice, http.StatusOK, http.MethodGet, mePath, nil)
	alice.Fails("permission_missing", http.MethodGet, connectionsPath, nil)

	disabled := true
	h.send[dtos.UserResponse](h.admin, http.StatusOK, http.MethodPatch, usersPath+"/"+string(me.ID), dtos.UpdateUserRequest{UserChange: domain.UserChange{Disabled: &disabled}})
	alice.Fails("unauthorized", http.MethodGet, mePath, nil)
}
