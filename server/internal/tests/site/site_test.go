package site_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/buildinfo"
	"magpie/internal/clients/fakes"
	"magpie/internal/config"
	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/dtos"
)

const (
	indexPage   = "<!doctype html>"
	chunkPath   = "/_app/immutable/nodes/0.current.js"
	versionPath = "/_app/version.json"
)

func newSite(t *testing.T, webDir string) *apptest.App {
	t.Helper()
	return apptest.New(t, fakes.NewTMDB, func(c config.Config) *controllers.SiteController {
		c.WebDir = webDir
		return controllers.NewSiteController(c)
	})
}

func TestAboutReportsTheVersionAndBuildDate(t *testing.T) {
	defer func(v, d string) { buildinfo.Version, buildinfo.BuildDate = v, d }(buildinfo.Version, buildinfo.BuildDate)
	a := newSite(t, "")
	user := a.As(domain.Principal{User: domain.NewID[domain.UserID]()})
	for _, c := range []struct{ version, buildDate string }{
		{"0.12.0", "2026-12-01T10:00:00Z"},
		{buildinfo.DevVersion, ""},
	} {
		buildinfo.Version, buildinfo.BuildDate = c.version, c.buildDate

		about := user.Get[dtos.AboutResponse]("/api/platform/about", nil)

		got := ""
		if about.BuildDate != nil {
			got = about.BuildDate.Format(time.RFC3339)
		}
		if about.Version != c.version || got != c.buildDate {
			t.Errorf("about = %+v, want version %s built %q", about, c.version, c.buildDate)
		}
	}
}

func TestTheOldHealthPathStillAnswersAProbe(t *testing.T) {
	answer := newSite(t, "").Visitor().Root().Do(http.MethodGet, "/api/health", nil)
	if answer.Code != http.StatusPermanentRedirect || answer.Header().Get("Location") != "/readyz" {
		t.Errorf("health = %d to %q, want a redirect to /readyz", answer.Code, answer.Header().Get("Location"))
	}
}

func TestTheWebApplicationIsServed(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"index.html": indexPage, chunkPath: "export {}", versionPath: `{"version":"1"}`} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	browser := newSite(t, root).Visitor().Root()

	const revalidate, immutable = "no-cache", "public, max-age=31536000, immutable"
	for path, want := range map[string]struct{ body, cache string }{
		"/":          {indexPage, revalidate},
		"/movies":    {indexPage, revalidate},
		"/titles/42": {indexPage, revalidate},
		versionPath:  {`{"version":"1"}`, revalidate},
		chunkPath:    {"export {}", immutable},
	} {
		rec := browser.Do(http.MethodGet, path, nil)
		if got := rec.Header().Get("Cache-Control"); rec.Code != http.StatusOK || rec.Body.String() != want.body || got != want.cache {
			t.Errorf("%s = %d %q with the cache %q, want %q with %q", path, rec.Code, rec.Body, got, want.body, want.cache)
		}
	}
	// A page from an older build asks for a chunk that no longer exists. With index.html as the answer, it reloads forever.
	for _, path := range []string{"/_app/immutable/nodes/0.stale.js", "/api/unknown"} {
		if rec := browser.Do(http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
}
