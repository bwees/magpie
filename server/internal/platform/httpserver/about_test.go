package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"

	"magpie/internal/platform/buildinfo"
)

func TestAboutReportsTheVersionAndBuildDate(t *testing.T) {
	const (
		version   = "0.12.0"
		buildDate = "2026-12-01T10:00:00Z"
	)
	defer func(v, d string) { buildinfo.Version, buildinfo.BuildDate = v, d }(buildinfo.Version, buildinfo.BuildDate)
	buildinfo.Version, buildinfo.BuildDate = version, buildDate

	rec := get(t, newTestServer(t, NewAboutController()), "/api/platform/about")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var body AboutResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Version != version || body.BuildDate == nil || body.BuildDate.Format("2006-01-02T15:04:05Z07:00") != buildDate {
		t.Errorf("about = %+v, want version %s built %s", body, version, buildDate)
	}
}

func TestAboutLeavesOutAnUnknownBuildDate(t *testing.T) {
	defer func(v, d string) { buildinfo.Version, buildinfo.BuildDate = v, d }(buildinfo.Version, buildinfo.BuildDate)
	buildinfo.Version, buildinfo.BuildDate = buildinfo.DevVersion, ""

	rec := get(t, newTestServer(t, NewAboutController()), "/api/platform/about")

	var body AboutResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Version != buildinfo.DevVersion || body.BuildDate != nil {
		t.Errorf("about = %+v, want a dev version with no build date", body)
	}
}
