package acquisition_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"magpie/internal/acquisition"
	"magpie/internal/acquisition/fakes"
	"magpie/internal/domain"
	"magpie/internal/platform/apptest"
)

func TestQualityEndpointsAreAdminOnlyExceptTheProfileList(t *testing.T) {
	requester := &domain.Principal{User: domain.NewID[domain.UserID]()}
	f := newFixture(t)
	handler := serve(f.app, requester)

	if rec := do(handler, http.MethodGet, "/api/acquisition/profiles", ""); rec.Code != http.StatusOK {
		t.Errorf("requester listing profiles = %d, want 200", rec.Code)
	}
	for _, r := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/acquisition/profiles/from-preset", `{"preset":"720P"}`},
		{http.MethodPost, "/api/acquisition/custom-formats/block-term", `{"term":"x"}`},
		{http.MethodGet, "/api/acquisition/custom-formats", ""},
		{http.MethodPost, "/api/acquisition/trash/sync", ""},
		{http.MethodGet, "/api/acquisition/settings", ""},
		{http.MethodPut, "/api/acquisition/settings", `{}`},
	} {
		if rec := do(handler, r.method, r.path, r.body); rec.Code != http.StatusForbidden {
			t.Errorf("requester %s %s = %d, want 403", r.method, r.path, rec.Code)
		}
	}
	f.app.Settle()
	if f.guides.Called(fakes.TrashGuidesCustomFormats) != 0 {
		t.Error("a requester queued a TRaSH sync")
	}
}

func TestProfileEndpoints(t *testing.T) {
	handler := serve(newFixture(t).app, admin())

	profiles := decode[[]acquisition.ProfileSummaryResponse](t, do(handler, http.MethodGet, "/api/acquisition/profiles", ""))
	if len(profiles) != 3 || profiles[0].Name != "1080p" {
		t.Fatalf("profiles = %+v, want the three presets", profiles)
	}
	cfg := decode[acquisition.AcquisitionSettingsResponse](t, do(handler, http.MethodGet, "/api/acquisition/settings", ""))
	if cfg.DefaultProfileID != profiles[0].ID || cfg.SettleWindowSeconds != 30 || cfg.DefaultDelayMinutes != 0 {
		t.Errorf("settings = %+v", cfg)
	}

	if rec := do(handler, http.MethodPost, "/api/acquisition/profiles/from-preset", `{"preset":"1080P"}`); rec.Code != http.StatusConflict {
		t.Errorf("duplicate preset = %d, want 409", rec.Code)
	} else if p := apptest.Problem(t, rec); p.Code != acquisition.ErrNameTaken.Code {
		t.Errorf("problem code = %q", p.Code)
	}

	body := `{"name":"Remux","upgradeAllowed":true,"cutoff":0,"minFormatScore":0,"cutoffFormatScore":0,"minUpgradeFormatScore":0,"propersMode":"PREFER_AND_UPGRADE","formatScores":[],
		"items":[{"qualityIds":[30],"allowed":true,"minMbPerMin":10,"preferredMbPerMin":100,"maxMbPerMin":200},
		         {"groupName":"WEB 1080p","qualityIds":[3,15],"allowed":true,"minMbPerMin":0,"preferredMbPerMin":0,"maxMbPerMin":0}]}`
	rec := do(handler, http.MethodPost, "/api/acquisition/profiles", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	created := decode[acquisition.ProfileResponse](t, rec)
	if len(created.Items) != 2 || created.Items[1].Group == nil || created.Items[1].Qualities[1].Name != "WEBRip-1080p" {
		t.Errorf("created = %+v", created)
	}

	invalid := strings.Replace(body, `"cutoff":0`, `"cutoff":5`, 1)
	if rec := do(handler, http.MethodPut, "/api/acquisition/profiles/"+string(created.ID), invalid); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid update = %d, want 422", rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/api/acquisition/profiles/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown profile = %d, want 404", rec.Code)
	}
	if rec := do(handler, http.MethodDelete, "/api/acquisition/profiles/"+string(cfg.DefaultProfileID), ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting the default = %d, want 409", rec.Code)
	}
	if rec := do(handler, http.MethodDelete, "/api/acquisition/profiles/"+string(created.ID), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d, want 204", rec.Code)
	}
}

func TestUpgradesEnabledLeftOutKeepsTheStoredValue(t *testing.T) {
	handler := serve(newFixture(t).app, admin())
	profiles := decode[[]acquisition.ProfileSummaryResponse](t, do(handler, http.MethodGet, "/api/acquisition/profiles", ""))

	for _, step := range []struct {
		field string
		want  bool
	}{
		{"", true},
		{`,"upgradesEnabled":false`, false},
		{"", false},
		{`,"upgradesEnabled":true`, true},
	} {
		body := fmt.Sprintf(`{"defaultProfileId":%q,"defaultDelayMinutes":0,"settleWindowSeconds":30,"trashSyncEnabled":true%s}`, profiles[0].ID, step.field)
		rec := do(handler, http.MethodPut, "/api/acquisition/settings", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", body, rec.Code, rec.Body)
		}
		if got := decode[acquisition.AcquisitionSettingsResponse](t, rec).UpgradesEnabled; got != step.want {
			t.Errorf("PUT %s: upgradesEnabled = %v, want %v", body, got, step.want)
		}
	}
}

func TestSettingsBlockTermAndTrashEndpoints(t *testing.T) {
	f := newFixture(t)
	handler := serve(f.app, admin())
	profiles := decode[[]acquisition.ProfileSummaryResponse](t, do(handler, http.MethodGet, "/api/acquisition/profiles", ""))

	put := func(delay, settle int) int {
		body := fmt.Sprintf(`{"defaultProfileId":%q,"defaultDelayMinutes":%d,"settleWindowSeconds":%d,"trashSyncEnabled":false}`, profiles[1].ID, delay, settle)
		return do(handler, http.MethodPut, "/api/acquisition/settings", body).Code
	}
	if code := put(1441, 30); code != http.StatusUnprocessableEntity {
		t.Errorf("delay 1441 = %d, want 422", code)
	}
	if code := put(120, 4); code != http.StatusUnprocessableEntity {
		t.Errorf("settle 4 s = %d, want 422", code)
	}
	if code := put(120, 60); code != http.StatusOK {
		t.Errorf("valid settings = %d", code)
	}

	rec := do(handler, http.MethodPost, "/api/acquisition/custom-formats/block-term", `{"term":"CAM"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("block term = %d %s", rec.Code, rec.Body)
	}
	blocked := decode[acquisition.CustomFormatResponse](t, rec)
	p := decode[acquisition.ProfileResponse](t, do(handler, http.MethodGet, "/api/acquisition/profiles/"+string(profiles[2].ID), ""))
	if len(p.FormatScores) != 1 || p.FormatScores[0].FormatID != blocked.ID || p.FormatScores[0].Score != acquisition.BlockTermScore {
		t.Errorf("scores = %+v", p.FormatScores)
	}

	status := decode[acquisition.TrashStatusResponse](t, do(handler, http.MethodPost, "/api/acquisition/trash/sync", ""))
	if status.Enabled {
		t.Errorf("sync now = %+v, want the setting off", status)
	}
	f.app.Settle()
	if status = decode[acquisition.TrashStatusResponse](t, do(handler, http.MethodGet, "/api/acquisition/trash/status", "")); status.LastSyncedAt == nil {
		t.Errorf("status = %+v, want one sync also with the setting off", status)
	}
	if guide := decode[[]acquisition.TrashProfileResponse](t, do(handler, http.MethodGet, "/api/acquisition/trash/profiles", "")); len(guide) != 0 {
		t.Errorf("guide profiles after a sync of nothing = %+v", guide)
	}
}
