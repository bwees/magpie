package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"magpie/internal/platform/buildinfo"
)

func TestAboutReportsTheVersionAndBuildDate(t *testing.T) {
	defer func(v, d string) { buildinfo.Version, buildinfo.BuildDate = v, d }(buildinfo.Version, buildinfo.BuildDate)
	for _, c := range []struct{ version, buildDate string }{
		{"0.12.0", "2026-12-01T10:00:00Z"},
		{buildinfo.DevVersion, ""},
	} {
		buildinfo.Version, buildinfo.BuildDate = c.version, c.buildDate

		rec := get(t, newTestServer(t, NewAboutController()), "/api/platform/about")

		var body AboutResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status = %d, decode: %v", rec.Code, err)
		}
		got := ""
		if body.BuildDate != nil {
			got = body.BuildDate.Format(time.RFC3339)
		}
		if body.Version != c.version || got != c.buildDate {
			t.Errorf("about = %+v, want version %s built %q", body, c.version, c.buildDate)
		}
	}
}
