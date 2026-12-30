package identity_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/services"
)

const (
	pathMerge    = "/api/identity/local-admin/merge"
	codeNotFound = "not_found"
)

func (e *env) merge(into domain.UserID, cookie *http.Cookie) (status int, me dtos.MeResponse, problem string) {
	e.t.Helper()
	rec := e.do(http.MethodPost, pathMerge, dtos.MergeLocalAdminRequest{JellyfinUser: into}, cookie)
	if rec.Code != http.StatusOK {
		return rec.Code, me, problemCode(e.t, rec)
	}
	return rec.Code, decode[dtos.MeResponse](e.t, rec), ""
}

func TestMergingTheLocalAdminKeepsOneUserWithEverythingOfBoth(t *testing.T) {
	e := newEnv(t)
	local := e.localAdmin()
	user, userCookie := e.requester(alice, alicePassword)
	shared, onlyLocal := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	requests := e.app.Get[*repositories.RequestRepository]()
	request := models.RequestRow{
		ID: domain.NewID[domain.RequestID](), UserID: local.ID, DecidedBy: &local.ID, Kind: domain.MediaKindMovie, Scope: string(domain.ScopeMovie),
		Status: domain.StatusApproved, CreatedAt: e.app.Now(),
	}
	notice := func(user domain.UserID, event string) *models.NotificationRow {
		return &models.NotificationRow{ID: string(domain.NewID[domain.RequestID]()), UserID: string(user), EventID: event, CreatedAt: e.app.Now()}
	}
	err := e.db.Write(context.Background(), func(ctx context.Context) error {
		if _, err := requests.AddOwners(ctx, shared, []domain.UserID{local.ID, user.ID}); err != nil {
			return err
		}
		if _, err := requests.AddOwners(ctx, onlyLocal, []domain.UserID{local.ID}); err != nil {
			return err
		}
		tables := database.Tables(ctx, e.db)
		if err := tables.Requests.Insert(ctx, &request); err != nil {
			return err
		}
		_, err := tables.Notifications.InsertMany(ctx, []*models.NotificationRow{
			notice(local.ID, "both"), notice(user.ID, "both"), notice(local.ID, "local"),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	status, me, problem := e.merge(user.ID, e.admin)

	if status != http.StatusOK || me.ID != user.ID || me.Username != adminUsername || me.Role != domain.RoleAdmin || !me.LocalAdmin || !me.Jellyfin {
		t.Fatalf("merge = %d %s: %+v", status, problem, me)
	}
	if n := e.userCount(); n != 1 {
		t.Errorf("users = %d, want 1", n)
	}
	owned, err := requests.OwnedTitles(t.Context(), user.ID)
	if want := slices.Sorted(slices.Values([]domain.TitleID{shared, onlyLocal})); err != nil || !slices.Equal(slices.Sorted(slices.Values(owned)), want) {
		t.Errorf("owned titles = %v, %v, want %v", owned, err, want)
	}
	if got, err := requests.RequestRow(t.Context(), request.ID); err != nil || got.UserID != user.ID || *got.DecidedBy != user.ID {
		t.Errorf("request = %+v, %v, want it to belong to the merged user", got, err)
	}
	tables := database.Tables(t.Context(), e.db)
	notices, err := tables.Notifications.AllRows().All(t.Context())
	if err != nil || len(notices) != 2 || slices.ContainsFunc(notices, func(n *models.NotificationRow) bool { return n.UserID != string(user.ID) }) {
		t.Errorf("notices = %+v, %v, want one of each event", notices, err)
	}
	for name, cookie := range map[string]*http.Cookie{"local": e.admin, "Jellyfin": userCookie} {
		if got := decode[dtos.MeResponse](t, e.do(http.MethodGet, pathMe, nil, cookie)); got.ID != user.ID {
			t.Errorf("the %s session is of %q, want the merged user", name, got.ID)
		}
	}
	if rec := e.signInLocal(adminPassword); rec.Code != http.StatusOK || decode[dtos.MeResponse](t, rec).ID != user.ID {
		t.Errorf("local sign-in = %d, want the merged user", rec.Code)
	}
	e.signInJellyfin(aliceName, alicePassword)
	if n := e.userCount(); n != 1 {
		t.Errorf("users after a Jellyfin sign-in = %d, want 1", n)
	}
	if tagged := e.app.Jobs[services.TagTitle](); len(tagged) != 2 {
		t.Errorf("tag jobs = %+v, want one for each title of the local admin", tagged)
	}
	changed := e.app.Events[events.AccessChanged]()
	for _, id := range []domain.UserID{local.ID, user.ID} {
		if !slices.Contains(changed, events.AccessChanged{User: id}) {
			t.Errorf("AccessChanged = %+v, want one for %s", changed, id)
		}
	}
	if status, _, problem := e.merge(user.ID, e.admin); status != http.StatusConflict || problem != services.ErrAlreadyMerged.Code {
		t.Errorf("second merge = %d %s, want 409", status, problem)
	}
}

func TestAMergeIsRefused(t *testing.T) {
	e := newEnv(t)
	local := e.localAdmin()
	user, userCookie := e.requester(alice, alicePassword)
	disabled, _ := e.requester(bob, bobPassword)
	for id, change := range map[domain.UserID]domain.UserChange{user.ID: {Role: ptr(domain.RoleAdmin)}, disabled.ID: {Disabled: ptr(true)}} {
		if rec := e.patchUser(id, change, e.admin); rec.Code != http.StatusOK {
			t.Fatalf("patch = %d: %s", rec.Code, rec.Body)
		}
	}

	for name, c := range map[string]struct {
		into   domain.UserID
		cookie *http.Cookie
		want   string
	}{
		"by a different admin":         {user.ID, userCookie, services.ErrNotLocalAdmin.Code},
		"with a disabled user":         {disabled.ID, e.admin, services.ErrNotJellyfinUser.Code},
		"with the local admin":         {local.ID, e.admin, services.ErrNotJellyfinUser.Code},
		"with a user who is not there": {"missing", e.admin, codeNotFound},
	} {
		if status, _, problem := e.merge(c.into, c.cookie); problem != c.want {
			t.Errorf("merge %s = %d %q, want %q", name, status, problem, c.want)
		}
	}
	if n := e.userCount(); n != 3 {
		t.Errorf("users = %d, want 3", n)
	}
}
