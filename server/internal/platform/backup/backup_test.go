package backup

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/platform/restart"

	"github.com/bwees/gusset/gussettest"
)

type fixture struct {
	app     *apptest.App
	service *Service
	restart *restart.Request
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	request := &restart.Request{}
	a := apptest.New(t, []db.MigrationSet{}, NewController, NewService, restart.New, apptest.Value(request))
	return fixture{app: a, service: a.Get[*Service](), restart: request}
}

func (f fixture) configure(t *testing.T, s Settings) {
	t.Helper()
	if err := SettingsKey.Set(context.Background(), f.service.store, s); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) names(t *testing.T) []string {
	t.Helper()
	backups, err := f.service.List()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, b := range backups {
		names = append(names, b.Name)
	}
	slices.Sort(names)
	return names
}

func (f fixture) admin() *gussettest.Client {
	return f.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})
}

func TestDailyKeepsConfiguredCount(t *testing.T) {
	f := newFixture(t)
	f.configure(t, Settings{Enabled: true, Time: DefaultTime, Keep: 2})
	for range 3 {
		f.app.Advance(24 * time.Hour)
	}
	want := []string{db.BackupName(db.BackupKindDaily, f.app.Now().AddDate(0, 0, -1)), db.BackupName(db.BackupKindDaily, f.app.Now())}
	if got := f.names(t); !slices.Equal(got, want) {
		t.Errorf("backups = %v, want the newest two: %v", got, want)
	}
}

func TestScheduleFollowsSettings(t *testing.T) {
	f := newFixture(t)
	f.app.Advance(14 * time.Hour) // from 12:00 to 02:00
	if got := f.names(t); len(got) != 0 {
		t.Errorf("backups before 03:00: %v", got)
	}
	f.app.Advance(time.Hour)
	if got := f.names(t); len(got) != 1 {
		t.Errorf("backups at 03:00: %v, want one", got)
	}
	f.configure(t, Settings{Enabled: false, Time: DefaultTime, Keep: DefaultKeep})
	f.app.Advance(24 * time.Hour)
	if got := f.names(t); len(got) != 1 {
		t.Errorf("backups while the schedule is off: %v, want one", got)
	}
}

func TestSettingsValidation(t *testing.T) {
	cases := []Settings{
		{Time: DefaultTime, Keep: 0},
		{Time: DefaultTime, Keep: MaxKeep + 1},
		{Time: "25:00", Keep: DefaultKeep},
		{Time: "3am", Keep: DefaultKeep},
	}
	for _, s := range cases {
		if _, err := s.schedule(); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("schedule(%+v) = %v, want ErrInvalidSettings", s, err)
		}
	}
}

func TestEndpointsAreAdminOnly(t *testing.T) {
	f := newFixture(t)
	cases := map[string]struct {
		client *gussettest.Client
		want   int
	}{
		"anonymous": {f.app.Visitor().Root(), http.StatusUnauthorized},
		"requester": {f.app.As(domain.Principal{User: domain.NewID[domain.UserID]()}), http.StatusForbidden},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if rec := tc.client.Do(http.MethodGet, "/api/platform/backups", nil); rec.Code != tc.want {
				t.Errorf("list status = %d, want %d", rec.Code, tc.want)
			}
			if rec := tc.client.Do(http.MethodPost, "/api/platform/backups", nil); rec.Code != tc.want {
				t.Errorf("back up now status = %d, want %d", rec.Code, tc.want)
			}
			if rec := tc.client.Do(http.MethodPost, "/api/platform/backups/magpie-2026-10-11.db/restore", nil); rec.Code != tc.want {
				t.Errorf("restore status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
	if f.app.StopRequested() {
		t.Error("a non-admin triggered a restart")
	}
}

func TestAdminBacksUpNow(t *testing.T) {
	f := newFixture(t)
	admin := f.admin()

	rec := admin.Do(http.MethodPost, "/api/platform/backups", nil)
	var created BackupResponse
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("back up now: %d %v", rec.Code, err)
	}
	if created.Kind != db.BackupKindManual || created.Size == 0 {
		t.Errorf("created %+v, want a manual backup", created)
	}
	backups, err := f.service.List()
	if err != nil || len(backups) != 1 || backups[0].Name != created.Name {
		t.Errorf("listed %+v, %v; want the manual backup", backups, err)
	}
}

func TestAdminListsAndRestores(t *testing.T) {
	f := newFixture(t)
	f.app.Advance(24 * time.Hour)
	backup := f.names(t)[0]
	admin := f.admin()

	rec := admin.Do(http.MethodGet, "/api/platform/backups", nil)
	var listed []BackupResponse
	if err := json.NewDecoder(rec.Body).Decode(&listed); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("list: %d %v", rec.Code, err)
	}
	if len(listed) != 1 || listed[0].Name != backup || listed[0].Kind != db.BackupKindDaily {
		t.Fatalf("listed %+v", listed)
	}

	if rec := admin.Do(http.MethodPost, "/api/platform/backups/magpie-1999-01-01.db/restore", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown backup status = %d, want 404", rec.Code)
	}

	rec = admin.Do(http.MethodPost, "/api/platform/backups/"+backup+"/restore", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("restore status = %d, want 202: %s", rec.Code, rec.Body)
	}
	if !f.app.StopRequested() || !f.restart.Asked() {
		t.Error("the server does not restart")
	}
	if _, err := os.Stat(f.service.db.Path() + ".restore"); err != nil {
		t.Errorf("restore not staged: %v", err)
	}
}
