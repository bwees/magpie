package identity_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/skudra-go/ant"
)

const (
	bobJellyfinID = "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
	bobName       = "bob"
	bobPassword   = "bob jellyfin password"
)

var bob = clients.JellyfinUser{ID: bobJellyfinID, Name: bobName}

func TestAdminListsUsers(t *testing.T) {
	e := newEnv(t)
	e.requester(alice, alicePassword)

	users := e.listUsers()
	if len(users) != 2 || users[0].Username != adminUsername || users[1].Username != aliceName {
		t.Fatalf("users = %+v, want admin then alice", users)
	}
	if users[0].Source != events.UserSourceLocal || !users[0].LocalAdmin || users[1].Source != events.UserSourceJellyfin {
		t.Errorf("sources = %s/%v, %s", users[0].Source, users[0].LocalAdmin, users[1].Source)
	}
	if users[1].LastLoginAt == nil {
		t.Errorf("alice has no last sign-in time")
	}
}

func TestAdminChangesRoleAndToggles(t *testing.T) {
	e := newEnv(t)
	user, _ := e.requester(alice, alicePassword)

	rec := e.patchUser(user.ID, domain.UserChange{AutoApproveTV: ptr(true), ReportIssues: ptr(false)}, e.admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch = %d: %s", rec.Code, rec.Body)
	}
	got := decode[dtos.UserResponse](t, rec)
	want := domain.Permissions{AutoApproveTV: true}
	if got.Permissions != want || got.Role != domain.RoleRequester {
		t.Errorf("after patch = %+v, want %+v", got, want)
	}

	rec = e.patchUser(user.ID, domain.UserChange{Role: ptr(domain.RoleAdmin)}, e.admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("promote = %d: %s", rec.Code, rec.Body)
	}
	if got := decode[dtos.UserResponse](t, rec); got.Role != domain.RoleAdmin || !got.Permissions.ViewOthersRequests {
		t.Errorf("promoted = %+v, want an admin with every permission", got)
	}
}

func TestUnknownRoleIsRejected(t *testing.T) {
	e := newEnv(t)
	user, _ := e.requester(alice, alicePassword)

	if rec := e.patchUser(user.ID, domain.UserChange{Role: ptr(domain.Role("OWNER"))}, e.admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("patch with role OWNER = %d, want 422", rec.Code)
	}
}

func TestPatchingAnUnknownUserIsNotFound(t *testing.T) {
	e := newEnv(t)
	if rec := e.patchUser(domain.UserID("missing"), domain.UserChange{Disabled: ptr(true)}, e.admin); rec.Code != http.StatusNotFound {
		t.Errorf("patch unknown user = %d, want 404", rec.Code)
	}
}

// Seed 9.
func TestTheLastAdminCannotBeDemotedOrDisabled(t *testing.T) {
	e := newEnv(t)
	admin := e.localAdmin()

	for name, change := range map[string]domain.UserChange{
		"demote":  {Role: ptr(domain.RoleRequester)},
		"disable": {Disabled: ptr(true)},
	} {
		rec := e.patchUser(admin.ID, change, e.admin)
		if rec.Code != http.StatusConflict {
			t.Errorf("%s the last admin = %d, want 409", name, rec.Code)
			continue
		}
		if got := problemCode(t, rec); got != services.ErrLastAdmin.Code {
			t.Errorf("%s code = %q, want %q", name, got, services.ErrLastAdmin.Code)
		}
	}
	if got := e.localAdmin(); got != admin {
		t.Errorf("admin changed: %+v, was %+v", got, admin)
	}
}

func TestTheLocalAdminCannotBeChanged(t *testing.T) {
	e := newEnv(t)
	local := e.localAdmin()
	promoted, cookie := e.requester(alice, alicePassword)
	if rec := e.patchUser(promoted.ID, domain.UserChange{Role: ptr(domain.RoleAdmin)}, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("promote = %d", rec.Code)
	}

	for name, change := range map[string]domain.UserChange{
		"demote":  {Role: ptr(domain.RoleRequester)},
		"disable": {Disabled: ptr(true)},
	} {
		rec := e.patchUser(local.ID, change, cookie)
		if rec.Code != http.StatusConflict {
			t.Errorf("%s the local admin = %d, want 409", name, rec.Code)
			continue
		}
		if got := problemCode(t, rec); got != services.ErrLocalAdminLocked.Code {
			t.Errorf("%s code = %q, want %q", name, got, services.ErrLocalAdminLocked.Code)
		}
	}
}

func TestAdminsCannotChangeThemselves(t *testing.T) {
	e := newEnv(t)
	promoted, cookie := e.requester(alice, alicePassword)
	if rec := e.patchUser(promoted.ID, domain.UserChange{Role: ptr(domain.RoleAdmin)}, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("promote = %d", rec.Code)
	}

	rec := e.patchUser(promoted.ID, domain.UserChange{Role: ptr(domain.RoleRequester)}, cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demote yourself = %d, want 403", rec.Code)
	}
	if got := problemCode(t, rec); got != services.ErrOwnAccount.Code {
		t.Errorf("code = %q, want %q", got, services.ErrOwnAccount.Code)
	}
}

// Seed 10.
func TestRequestersCannotPatchTheirOwnToggles(t *testing.T) {
	e := newEnv(t)
	user, cookie := e.requester(alice, alicePassword)

	rec := e.patchUser(user.ID, domain.UserChange{AutoApproveMovies: ptr(true)}, cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("requester patching themselves = %d, want 403", rec.Code)
	}
	if got := e.userByJellyfinID(aliceJellyfinID).Permissions.AutoApproveMovies; got {
		t.Errorf("auto-approve movies changed to %v", got)
	}
}

// Seed 13.
func TestDisablingAUserDeletesTheirSessions(t *testing.T) {
	e := newEnv(t)
	user, first := e.requester(alice, alicePassword)
	second := e.signInJellyfin(aliceName, alicePassword)
	_, other := e.requester(bob, bobPassword)

	if rec := e.patchUser(user.ID, domain.UserChange{Disabled: ptr(true)}, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("disable = %d: %s", rec.Code, rec.Body)
	}

	for name, cookie := range map[string]*http.Cookie{"first": first, "second": second} {
		if rec := e.do(http.MethodGet, pathMe, nil, cookie); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s session after disable = %d, want 401", name, rec.Code)
		}
	}
	if left := e.sessionsOf(user.ID); left != 0 {
		t.Errorf("%d sessions left for the disabled user", left)
	}
	if rec := e.do(http.MethodGet, pathMe, nil, other); rec.Code != http.StatusOK {
		t.Errorf("another user's session = %d, want 200", rec.Code)
	}
}

func TestASessionOfADisabledUserDoesNotWork(t *testing.T) {
	e := newEnv(t)
	user, cookie := e.requester(alice, alicePassword)
	err := e.db.Write(context.Background(), func(ctx context.Context) error {
		_, err := database.Tables(ctx, e.db).Users.Where(ant.Eq(&models.Users.ID, user.ID)).Update(ctx, ant.Set(&models.Users.Disabled, true))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if rec := e.do(http.MethodGet, pathMe, nil, cookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("me = %d, want 401", rec.Code)
	}
}

func TestEachChangeOfTheAccessIsPublished(t *testing.T) {
	e := newEnv(t)
	user, _ := e.requester(alice, alicePassword)

	changes := []domain.UserChange{{Role: ptr(domain.RoleAdmin)}, {ManageFiles: ptr(true)}, {Disabled: ptr(true)}}
	for _, change := range append(changes, changes...) { // the second time changes nothing
		if rec := e.patchUser(user.ID, change, e.admin); rec.Code != http.StatusOK {
			t.Fatalf("patch = %d: %s", rec.Code, rec.Body)
		}
	}

	want := slices.Repeat([]events.AccessChanged{{User: user.ID}}, len(changes))
	if got := e.app.Events[events.AccessChanged](); !slices.Equal(got, want) {
		t.Errorf("AccessChanged = %v, want %v", got, want)
	}
}

func TestDefaultsStartWithReportIssuesOnly(t *testing.T) {
	e := newEnv(t)

	rec := e.do(http.MethodGet, pathDefaults, nil, e.admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("get defaults = %d", rec.Code)
	}
	if got, want := decode[domain.Permissions](t, rec), (domain.Permissions{ReportIssues: true}); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
	settings := decode[services.SignInSettings](t, e.do(http.MethodGet, pathSignInSettings, nil, e.admin))
	if !settings.AllowJellyfin {
		t.Errorf("Jellyfin sign-in is off by default")
	}
}

func TestUserAdminRoutesAreForAdminsOnly(t *testing.T) {
	e := newEnv(t)
	_, cookie := e.requester(alice, alicePassword)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, pathUsers},
		{http.MethodGet, pathDefaults},
		{http.MethodPut, pathDefaults},
		{http.MethodGet, pathSignInSettings},
		{http.MethodPut, pathSignInSettings},
	} {
		if rec := e.do(route.method, route.path, domain.Permissions{}, cookie); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as a requester = %d, want 403", route.method, route.path, rec.Code)
		}
	}
}

func TestJellyfinUserNamedLikeTheLocalAdminGetsADistinctUsername(t *testing.T) {
	e := newEnv(t)
	namesake := clients.JellyfinUser{ID: aliceJellyfinID, Name: adminUsername}
	e.requester(namesake, alicePassword)

	user := e.userByJellyfinID(aliceJellyfinID)
	if user.Username == adminUsername || user.LocalAdmin || user.Role != domain.RoleRequester {
		t.Errorf("namesake = %+v, want a separate requester", user)
	}
	if user.DisplayName != adminUsername {
		t.Errorf("display name = %q, want %q", user.DisplayName, adminUsername)
	}
}
