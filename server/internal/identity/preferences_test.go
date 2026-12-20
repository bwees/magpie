package identity_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"magpie/internal/identity"
	"magpie/internal/identity/fakes"
)

const pathPreferences = pathMe + "/preferences"

func (e *env) setOnlyOwnTitles(on bool, cookie *http.Cookie) identity.MeResponse {
	e.t.Helper()
	rec := e.do(http.MethodPut, pathPreferences, identity.PreferencesRequest{OnlyOwnTitles: on}, cookie)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("preferences = %d: %s", rec.Code, rec.Body)
	}
	var me identity.MeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		e.t.Fatal(err)
	}
	return me
}

func TestOnlyOwnTitlesFiltersTheUsersJellyfinAccount(t *testing.T) {
	e := newEnv(t)
	e.jellyfin.AddUser(alice, alicePassword)
	cookie := e.signInJellyfin(aliceName, alicePassword)
	user := e.userByJellyfinID(aliceJellyfinID)

	if me := e.setOnlyOwnTitles(true, cookie); !me.OnlyOwnTitles {
		t.Errorf("me = %+v, want onlyOwnTitles", me)
	}
	if filtered, on := e.filter.Filtered(aliceJellyfinID); !on || filtered != user.ID {
		t.Errorf("Jellyfin filter = %s, %v; want alice's user", filtered, on)
	}
	if got := e.userByJellyfinID(aliceJellyfinID); !got.OnlyOwnTitles {
		t.Errorf("stored user = %+v, want onlyOwnTitles", got)
	}

	if me := e.setOnlyOwnTitles(false, cookie); me.OnlyOwnTitles {
		t.Errorf("me = %+v, want onlyOwnTitles off", me)
	}
	if _, on := e.filter.Filtered(aliceJellyfinID); on {
		t.Error("Jellyfin filter still on")
	}
}

func TestAJellyfinErrorKeepsTheChoiceAsItWas(t *testing.T) {
	e := newEnv(t)
	e.jellyfin.AddUser(alice, alicePassword)
	cookie := e.signInJellyfin(aliceName, alicePassword)
	e.filter.FailNext(fakes.JellyfinFilterShowOnlyOwnTitles, identity.ErrUnavailable)

	rec := e.do(http.MethodPut, pathPreferences, identity.PreferencesRequest{OnlyOwnTitles: true}, cookie)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("preferences = %d: %s, want 503", rec.Code, rec.Body)
	}
	if got := e.userByJellyfinID(aliceJellyfinID); got.OnlyOwnTitles {
		t.Errorf("stored user = %+v, want the choice unchanged", got)
	}
}

func TestTheLocalAdminChoosesWithoutAJellyfinAccount(t *testing.T) {
	e := newEnv(t)

	if me := e.setOnlyOwnTitles(true, e.admin); !me.OnlyOwnTitles {
		t.Errorf("me = %+v, want onlyOwnTitles", me)
	}
}
