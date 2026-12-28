package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/dtos"

	"github.com/bwees/gusset/gussettest"
)

const pathAPIKeys = "/api/identity/api-keys"

func (e *env) createAPIKey(owner *http.Cookie) (dtos.CreatedAPIKeyResponse, *gussettest.Client) {
	e.t.Helper()
	rec := e.do(http.MethodPost, pathAPIKeys, dtos.CreateAPIKeyRequest{Name: "Everyfin"}, owner)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("create = %d: %s", rec.Code, rec.Body)
	}
	created := decode[dtos.CreatedAPIKeyResponse](e.t, rec)
	return created, e.browser.With(domain.APIKeyHeader, created.Key)
}

func TestAPIKeyActsAsItsOwnerUntilItIsDeleted(t *testing.T) {
	e := newEnv(t)
	created, client := e.createAPIKey(e.admin)

	if rec := client.Do(http.MethodGet, pathUsers, nil); rec.Code != http.StatusOK {
		t.Errorf("admin route with the key = %d: %s", rec.Code, rec.Body)
	}
	if me := client.Get[dtos.MeResponse](pathMe, nil); me.Username != adminUsername {
		t.Errorf("me = %+v, want the owner", me)
	}
	live := client.Live("/api" + controllers.Path)

	list := client.Do(http.MethodGet, pathAPIKeys, nil)
	if keys := decode[[]dtos.APIKeyResponse](t, list); len(keys) != 1 || keys[0].Name != "Everyfin" || keys[0].Owner != adminUsername {
		t.Errorf("keys = %+v, want the new key", keys)
	}
	if strings.Contains(list.Body.String(), created.Key) {
		t.Error("the list has the text of the key")
	}

	for _, want := range []int{http.StatusNoContent, http.StatusNotFound} {
		if rec := e.do(http.MethodDelete, pathAPIKeys+"/"+string(created.ID), nil, e.admin); rec.Code != want {
			t.Errorf("delete = %d, want %d: %s", rec.Code, want, rec.Body)
		}
	}
	e.app.Settle()
	if !live.Closed() {
		t.Error("the live connection of the deleted key is open")
	}
	if rec := client.With("Cookie", e.admin.Name+"="+e.admin.Value).Do(http.MethodGet, pathMe, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("deleted key with a good session = %d, want 401", rec.Code)
	}
}

func TestAPIKeyFollowsTheRightsOfItsOwner(t *testing.T) {
	e := newEnv(t)
	user, cookie := e.requester(alice, alicePassword)
	if rec := e.do(http.MethodPost, pathAPIKeys, dtos.CreateAPIKeyRequest{Name: "Mine"}, cookie); rec.Code != http.StatusForbidden {
		t.Errorf("create as a requester = %d, want 403", rec.Code)
	}

	e.patchUser(user.ID, domain.UserChange{Role: ptr(domain.RoleAdmin)}, e.admin)
	_, client := e.createAPIKey(cookie)
	e.patchUser(user.ID, domain.UserChange{Role: ptr(domain.RoleRequester)}, e.admin)
	if rec := client.Do(http.MethodGet, pathUsers, nil); rec.Code != http.StatusForbidden {
		t.Errorf("admin route after the demotion = %d, want 403", rec.Code)
	}
	e.patchUser(user.ID, domain.UserChange{Disabled: ptr(true)}, e.admin)
	if rec := client.Do(http.MethodGet, pathMe, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("key of a disabled user = %d, want 401", rec.Code)
	}
}
