package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/owner"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
)

const (
	newPassword    = "staple battery horse"
	shortPassword  = "elevenchars"
	pathLogout     = "/api/identity/logout"
	pathPassword   = "/api/identity/local-admin/password"
	argon2idPrefix = "$argon2id$"
	// touchInterval and idle are the rules of gusset/session.
	touchInterval = time.Hour
	idle          = 90 * 24 * time.Hour
	// busyWriterLimit is well past SessionWriteWait, so a request that waits out the writer fails.
	busyWriterLimit = 5 * time.Second

	// oldPasswordHash is adminPassword, hashed by the code before gusset/secret.
	oldPasswordHash = "$argon2id$v=19$m=19456,t=2,p=1$gCnWx4GpZo2D2Reea07Q6A$Jyex2ttNAJajSe65DQYYzbxlvLCASOd0/xyGsXaBevA"
)

// Seed 1.
func TestSetupCreatesTheLocalAdminOnce(t *testing.T) {
	e := newEnv(t)

	users, err := e.repo.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || !users[0].LocalAdmin || users[0].Role != domain.RoleAdmin {
		t.Fatalf("users = %+v, want one local admin", users)
	}
	want := events.UserCreated{User: users[0].ID, Role: domain.RoleAdmin, Source: events.UserSourceLocal}
	if events := e.userCreated(); len(events) != 1 || events[0] != want {
		t.Errorf("UserCreated = %+v, want [%+v]", events, want)
	}
	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Errorf("me with the setup cookie = %d", rec.Code)
	}

	rec := e.do(http.MethodPost, pathSetup, dtos.CredentialsRequest{Username: "second", Password: adminPassword}, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second setup = %d, want 409", rec.Code)
	}
	if got := problemCode(t, rec); got != services.ErrSetupComplete.Code {
		t.Errorf("code = %q, want %q", got, services.ErrSetupComplete.Code)
	}
}

// Seed 2.
func TestEveryOtherRouteAnswersSetupRequired(t *testing.T) {
	e := newEnvWithoutAdmin(t, t.TempDir())

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, pathMe},
		{http.MethodPost, pathLoginLocal},
		{http.MethodPost, pathLogout},
		{http.MethodGet, pathUsers},
		{http.MethodGet, "/api/unknown"},
		{http.MethodGet, "/api/transcode/agents"},
	} {
		rec := e.do(route.method, route.path, dtos.CredentialsRequest{Username: adminUsername, Password: adminPassword}, nil)
		if rec.Code != http.StatusConflict {
			t.Errorf("%s %s = %d, want 409", route.method, route.path, rec.Code)
			continue
		}
		if got := problemCode(t, rec); got != "setup_required" {
			t.Errorf("%s %s code = %q, want setup_required", route.method, route.path, got)
		}
	}
	for path, want := range map[string]int{
		"/api/openapi.json":                       http.StatusOK,
		"/api/transcode/agents/ws":                http.StatusNotFound, // Transcode is not in this application
		"/api/transcode/agents/jobs/job-1/source": http.StatusNotFound,
	} {
		if rec := e.do(http.MethodGet, path, nil, nil); rec.Code != want {
			t.Errorf("%s during setup = %d, want %d", path, rec.Code, want)
		}
	}

	e.do(http.MethodPost, pathSetup, dtos.CredentialsRequest{Username: adminUsername, Password: adminPassword}, nil)
	if rec := e.do(http.MethodGet, pathMe, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("me without a session after setup = %d, want 401", rec.Code)
	}
}

func TestLocalAdminPasswordNeedsTwelveCharacters(t *testing.T) {
	e := newEnvWithoutAdmin(t, t.TempDir())
	rec := e.do(http.MethodPost, pathSetup, dtos.CredentialsRequest{Username: adminUsername, Password: shortPassword}, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("setup with %d chars = %d, want 422", len(shortPassword), rec.Code)
	}
	if got := problemCode(t, rec); got != services.ErrWeakPassword.Code {
		t.Errorf("code = %q, want %q", got, services.ErrWeakPassword.Code)
	}
}

func TestLocalAdminPasswordIsStoredWithArgon2id(t *testing.T) {
	e := newEnv(t)

	var hash string
	if err := e.db.Conn(context.Background()).Table(identityUsersTable).Where("is_local_admin").Pluck("password_hash", &hash).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, argon2idPrefix) || strings.Contains(hash, adminPassword) {
		t.Errorf("stored hash %q is not argon2id", hash)
	}
}

func TestSessionCookieIsStoredOnlyAsItsHash(t *testing.T) {
	e := newEnv(t)

	if !e.admin.HttpOnly || e.admin.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie HttpOnly=%v SameSite=%v, want HttpOnly Lax", e.admin.HttpOnly, e.admin.SameSite)
	}
	sum := sha256.Sum256([]byte(e.admin.Value))
	var stored []string
	if err := e.db.Conn(context.Background()).Table(identitySessionTable).Pluck("token_hash", &stored).Error; err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0] != hex.EncodeToString(sum[:]) {
		t.Errorf("stored %v, want only the SHA-256 of the cookie", stored)
	}
}

func TestLocalSignInAndSignOut(t *testing.T) {
	e := newEnv(t)

	if rec := e.signInLocal(wrongPassword); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", rec.Code)
	}
	rec := e.do(http.MethodPost, pathLoginLocal, dtos.CredentialsRequest{Username: strings.ToUpper(adminUsername), Password: adminPassword}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in = %d: %s", rec.Code, rec.Body)
	}
	cookie := sessionCookie(t, rec)

	me := decode[dtos.MeResponse](t, e.do(http.MethodGet, pathMe, nil, cookie))
	if me.Role != domain.RoleAdmin || !me.LocalAdmin || !me.Permissions.ReportIssues {
		t.Errorf("me = %+v", me)
	}

	rec = e.do(http.MethodPost, pathLogout, nil, cookie)
	if rec.Code != http.StatusOK || sessionCookie(t, rec).MaxAge >= 0 {
		t.Fatalf("logout = %d, %v, want 200 and no cookie", rec.Code, rec.Result().Cookies())
	}
	if rec := e.do(http.MethodGet, pathMe, nil, cookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("me after logout = %d, want 401", rec.Code)
	}
}

// Seed 14.
func TestTenFailedSignInsFromOneIPBlockTheEleventh(t *testing.T) {
	e := newEnv(t)

	for range failedSignInCap {
		if rec := e.signInLocal(wrongPassword); rec.Code != http.StatusUnauthorized {
			t.Fatalf("failed sign-in = %d, want 401", rec.Code)
		}
	}
	rec := e.signInLocal(adminPassword)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th sign-in = %d, want 429", rec.Code)
	}
	if got := problemCode(t, rec); got != services.ErrTooManySignIns.Code {
		t.Errorf("code = %q, want %q", got, services.ErrTooManySignIns.Code)
	}
	right := dtos.CredentialsRequest{Username: adminUsername, Password: adminPassword}
	if rec := do(e.app.Visitor().Root(), http.MethodPost, pathLoginLocal, right, nil); rec.Code != http.StatusOK {
		t.Errorf("sign-in from another IP = %d, want 200", rec.Code)
	}

	e.app.Advance(services.SignInWindow)
	if rec := e.signInLocal(adminPassword); rec.Code != http.StatusOK {
		t.Errorf("sign-in after the window = %d, want 200", rec.Code)
	}
}

func TestCorrectSignInsNeitherBlockNorForgiveTheFailures(t *testing.T) {
	e := newEnv(t)

	for range failedSignInCap - 1 {
		e.signInLocal(wrongPassword)
	}
	for range 2 {
		if rec := e.signInLocal(adminPassword); rec.Code != http.StatusOK {
			t.Fatalf("sign-in after 9 failures = %d, want 200", rec.Code)
		}
	}
	e.signInLocal(wrongPassword)
	if rec := e.signInLocal(adminPassword); rec.Code != http.StatusTooManyRequests {
		t.Errorf("sign-in after 10 failures = %d, want 429", rec.Code)
	}
}

// Seed 15.
func TestAnUnusedSessionIsRejectedAndDeleted(t *testing.T) {
	e := newEnv(t)

	e.app.Advance(idle)
	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after %v without use = %d, want 401", idle, rec.Code)
	}
	e.app.Advance(24 * time.Hour)
	if left := e.rowCount(identitySessionTable); left != 0 {
		t.Errorf("%d expired sessions left in the table", left)
	}
}

func TestAUsedSessionStaysAndIsTouchedAtMostEachHour(t *testing.T) {
	e := newEnv(t)
	created := e.storedSession(e.admin.Value)

	e.app.Advance(touchInterval - time.Minute)
	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("me = %d", rec.Code)
	}
	if got := e.storedSession(e.admin.Value); !got.UsedAt.Equal(created.UsedAt) {
		t.Errorf("used_at written after %v: %v", touchInterval-time.Minute, got.UsedAt)
	}

	e.app.Advance(time.Minute)
	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("me = %d", rec.Code)
	}
	if got := e.storedSession(e.admin.Value); !got.UsedAt.Equal(e.app.Now()) || !got.StartedAt.Equal(created.StartedAt) {
		t.Errorf("after %v: used=%v started=%v, want %v and %v", touchInterval, got.UsedAt, got.StartedAt, e.app.Now(), created.StartedAt)
	}

	e.app.Advance(idle - time.Minute)
	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Errorf("me inside the moved window = %d, want 200", rec.Code)
	}
}

func TestSessionTouchIsSkippedWhileTheWriterIsBusy(t *testing.T) {
	e := newEnv(t)
	created := e.storedSession(e.admin.Value)
	e.app.Advance(touchInterval)

	release := e.holdWriter()
	stuck := time.AfterFunc(busyWriterLimit, release)
	defer stuck.Stop()
	begun := time.Now()
	rec := e.do(http.MethodGet, pathMe, nil, e.admin)
	took := time.Since(begun)
	release()

	if rec.Code != http.StatusOK {
		t.Fatalf("me with a busy writer = %d, want 200", rec.Code)
	}
	if took >= busyWriterLimit {
		t.Errorf("waited %v for a busy writer", took)
	}
	if got := e.storedSession(e.admin.Value); !got.UsedAt.Equal(created.UsedAt) {
		t.Errorf("used_at = %v, want it untouched", got.UsedAt)
	}

	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("me with the writer free = %d", rec.Code)
	}
	if got := e.storedSession(e.admin.Value); !got.UsedAt.Equal(e.app.Now()) {
		t.Errorf("used_at = %v once the writer is free, want %v", got.UsedAt, e.app.Now())
	}
}

func TestAdminOnlyRoutesForbidRequesters(t *testing.T) {
	e := newEnv(t)
	_, requester := e.requester(bob, bobPassword)

	cases := map[string]struct {
		cookie *http.Cookie
		want   int
	}{
		"admin":     {e.admin, http.StatusOK},
		"requester": {requester, http.StatusForbidden},
		"anonymous": {nil, http.StatusUnauthorized},
	}
	for name, tc := range cases {
		if rec := e.do(http.MethodGet, pathUsers, nil, tc.cookie); rec.Code != tc.want {
			t.Errorf("%s = %d, want %d", name, rec.Code, tc.want)
		}
	}
}

func TestChangeLocalAdminPassword(t *testing.T) {
	e := newEnv(t)
	other := sessionCookie(t, e.signInLocal(adminPassword))
	change := func(current, next string) int {
		return e.do(http.MethodPut, pathPassword, dtos.ChangePasswordRequest{CurrentPassword: current, NewPassword: next}, e.admin).Code
	}

	if got := change(wrongPassword, newPassword); got != http.StatusUnauthorized {
		t.Errorf("wrong current password = %d, want 401", got)
	}
	if got := change(adminPassword, shortPassword); got != http.StatusUnprocessableEntity {
		t.Errorf("short new password = %d, want 422", got)
	}
	if got := change(adminPassword, newPassword); got != http.StatusOK {
		t.Fatalf("change = %d", got)
	}

	if rec := e.do(http.MethodGet, pathMe, nil, e.admin); rec.Code != http.StatusOK {
		t.Errorf("the session that changed the password = %d, want 200", rec.Code)
	}
	if rec := e.do(http.MethodGet, pathMe, nil, other); rec.Code != http.StatusUnauthorized {
		t.Errorf("the other session = %d, want 401", rec.Code)
	}
	if rec := e.signInLocal(adminPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("old password = %d, want 401", rec.Code)
	}
	if rec := e.signInLocal(newPassword); rec.Code != http.StatusOK {
		t.Errorf("new password = %d, want 200", rec.Code)
	}
}

func TestAPasswordChangeEndsTheLiveConnectionsOfTheOtherSessions(t *testing.T) {
	e := newEnv(t)
	connect := func(cookie *http.Cookie) *gussettest.Live {
		return e.browser.With("Cookie", cookie.Name+"="+cookie.Value).Live("/api" + controllers.Path)
	}
	current, other := connect(e.admin), connect(sessionCookie(t, e.signInLocal(adminPassword)))

	change := dtos.ChangePasswordRequest{CurrentPassword: adminPassword, NewPassword: newPassword}
	if rec := e.do(http.MethodPut, pathPassword, change, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("change = %d: %s", rec.Code, rec.Body)
	}
	e.app.Settle()

	if current.Closed() {
		t.Error("the session that changed the password lost its live connection")
	}
	if !other.Closed() {
		t.Error("the other session is still connected")
	}
}

// The database of an older version has its own password hashes, and sessions with an expiry.
func TestAnOlderDatabaseKeepsThePasswordAndTheSessions(t *testing.T) {
	const live, expired = "live-token", "expired-token"
	dir := t.TempDir()
	migrations := database.Migrations()
	for i, set := range migrations {
		if set.Owner == owner.Identity {
			migrations[i].FS = migrationsBefore(t, set.FS, "00004")
		}
	}
	d, err := database.Open(context.Background(), dir, migrations...)
	if err != nil {
		t.Fatal(err)
	}
	admin := domain.NewID[domain.UserID]()
	err = d.Write(context.Background(), func(ctx context.Context) error {
		if err := d.Conn(ctx).Exec(`INSERT INTO identity_users (id, username, display_name, role, is_local_admin, password_hash, created_at)
			VALUES (?, ?, ?, 'ADMIN', TRUE, ?, '2026-01-01 00:00:00.000')`, admin, adminUsername, adminUsername, oldPasswordHash).Error; err != nil {
			return err
		}
		for token, expires := range map[string]string{live: "2035-01-30 00:00:00.000", expired: "2026-01-30 00:00:00.000"} {
			sum := sha256.Sum256([]byte(token))
			if err := d.Conn(ctx).Exec(`INSERT INTO identity_sessions (token_hash, user_id, created_at, last_seen_at, expires_at)
				VALUES (?, ?, '2034-12-01 00:00:00.000', '2034-12-31 00:00:00.000', ?)`, hex.EncodeToString(sum[:]), admin, expires).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	e := newEnvWithoutAdmin(t, dir)

	for token, want := range map[string]int{live: http.StatusOK, expired: http.StatusUnauthorized} {
		if rec := e.do(http.MethodGet, pathMe, nil, &http.Cookie{Name: domain.SessionCookie, Value: token}); rec.Code != want {
			t.Errorf("me with %s = %d, want %d", token, rec.Code, want)
		}
	}
	if rec := e.signInLocal(adminPassword); rec.Code != http.StatusOK {
		t.Errorf("sign-in with the old hash = %d, want 200", rec.Code)
	}
	if rec := e.signInLocal(wrongPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong password with the old hash = %d, want 401", rec.Code)
	}
}

// migrationsBefore has the migrations with a lower number.
func migrationsBefore(t *testing.T, all fs.FS, number string) fs.FS {
	t.Helper()
	names, err := fs.Glob(all, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	older := fstest.MapFS{}
	for _, name := range names {
		if name >= number {
			continue
		}
		content, err := fs.ReadFile(all, name)
		if err != nil {
			t.Fatal(err)
		}
		older[name] = &fstest.MapFile{Data: content}
	}
	return older
}
