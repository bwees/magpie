package connections

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"magpie/internal/domain"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/platform/health"
	"magpie/internal/platform/settings"
)

const (
	pathConnections = "/api/platform/connections"
	qbURL           = "http://qbittorrent:8080"
	qbKey           = "qbt_secret"
	tmdbKey         = "tmdb-secret"
	probedVersion   = "5.2.1"
)

type stubProbe struct{ service platformapi.Service }

func (p stubProbe) Service() platformapi.Service { return p.service }

var errWrongKey = errors.New("the qBittorrent API key was rejected")

func (p stubProbe) Probe(_ context.Context, conns settings.Connections) (health.Result, error) {
	if conns.QBittorrent.APIKey != qbKey {
		return health.Result{}, errWrongKey
	}
	return health.Result{Version: probedVersion}, nil
}

type fixture struct {
	app   *apptest.App
	user  domain.Principal
	store *settings.Store
}

func newFixture(t *testing.T, user domain.Principal) fixture {
	t.Helper()
	probes := health.Probes{}
	for _, service := range health.Services {
		probes = append(probes, stubProbe{service})
	}
	a := apptest.New(t, []db.MigrationSet{}, NewController, NewService, health.NewChecker, apptest.Value(probes))
	return fixture{app: a, user: user, store: a.Get[*settings.Store]()}
}

func admin() domain.Principal {
	return domain.Principal{User: domain.NewID[domain.UserID](), Admin: true}
}

func (f fixture) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return f.app.As(f.user).Do(method, path, body)
}

func (f fixture) checks() []health.CheckService { return f.app.Jobs[health.CheckService]() }

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSecretsAreMaskedAndTheMaskKeepsTheStoredSecret(t *testing.T) {
	f := newFixture(t, admin())
	ctx := context.Background()

	saved := decode[ConnectionsResponse](t, f.do(t, http.MethodPut, pathConnections, UpdateConnectionsRequest{
		TMDB:        &settings.TMDBConnection{APIKey: tmdbKey},
		QBittorrent: &settings.QBittorrentConnection{URL: qbURL + "/", APIKey: qbKey},
	}))
	if saved.TMDB.APIKey != SecretMask || saved.QBittorrent.APIKey != SecretMask {
		t.Errorf("response leaks secrets: %+v %+v", saved.TMDB, saved.QBittorrent)
	}
	if saved.QBittorrent.URL != qbURL || saved.QBittorrent.Category != settings.DefaultQBittorrentCategory {
		t.Errorf("qBittorrent = %+v, want trimmed URL and the default category", saved.QBittorrent)
	}
	if saved.Prowlarr.APIKey != "" {
		t.Errorf("unset secret reads %q, want empty", saved.Prowlarr.APIKey)
	}

	got := decode[ConnectionsResponse](t, f.do(t, http.MethodGet, pathConnections, nil))
	if got.TMDB.APIKey != SecretMask {
		t.Errorf("GET tmdb key = %q, want mask", got.TMDB.APIKey)
	}

	decode[ConnectionsResponse](t, f.do(t, http.MethodPut, pathConnections, UpdateConnectionsRequest{
		QBittorrent: &settings.QBittorrentConnection{URL: qbURL, APIKey: SecretMask, Category: settings.DefaultQBittorrentCategory},
	}))
	stored, err := settings.QBittorrent.Get(ctx, f.store)
	if err != nil {
		t.Fatal(err)
	}
	if stored.APIKey != qbKey {
		t.Errorf("stored key = %q after sending the mask, want %q", stored.APIKey, qbKey)
	}
	tmdb, err := settings.TMDB.Get(ctx, f.store)
	if err != nil || tmdb.APIKey != tmdbKey {
		t.Errorf("TMDB key = %q, %v; a qBittorrent-only update must not touch it", tmdb.APIKey, err)
	}
}

func TestSavingQueuesAHealthCheckPerChangedService(t *testing.T) {
	f := newFixture(t, admin())
	decode[ConnectionsResponse](t, f.do(t, http.MethodPut, pathConnections, UpdateConnectionsRequest{
		TMDB:     &settings.TMDBConnection{APIKey: tmdbKey},
		Jellyfin: &settings.JellyfinConnection{URL: "http://jellyfin:8096", APIKey: "jf"},
	}))

	want := []health.CheckService{{Service: platformapi.ServiceTMDB}, {Service: platformapi.ServiceJellyfin}}
	if got := f.checks(); !slices.Equal(got, want) {
		t.Errorf("queued %+v, want %+v", got, want)
	}
}

func TestInvalidConnectionsAreRejected(t *testing.T) {
	f := newFixture(t, admin())
	for name, update := range map[string]UpdateConnectionsRequest{
		"relative URL":     {Prowlarr: &settings.ProwlarrConnection{URL: "prowlarr:9696"}},
		"ftp URL":          {Jellyfin: &settings.JellyfinConnection{URL: "ftp://jellyfin"}},
		"category casing":  {QBittorrent: &settings.QBittorrentConnection{URL: qbURL, Category: "Magpie"}},
		"category symbols": {QBittorrent: &settings.QBittorrentConnection{URL: qbURL, Category: "tv_shows"}},
		"half a mapping":   {QBittorrent: &settings.QBittorrentConnection{URL: qbURL, RemotePath: "/data/torrents"}},
	} {
		if rec := f.do(t, http.MethodPut, pathConnections, update); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", name, rec.Code)
		}
	}
	if got := f.checks(); len(got) != 0 {
		t.Errorf("rejected updates queued %+v", got)
	}
}

func TestConnectionsAreAdminOnly(t *testing.T) {
	requester := domain.Principal{User: domain.NewID[domain.UserID]()}
	f := newFixture(t, requester)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, pathConnections},
		{http.MethodPut, pathConnections},
		{http.MethodPost, pathConnections + "/tmdb/probe"},
	} {
		if rec := f.do(t, route.method, route.path, UpdateConnectionsRequest{}); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s = %d, want 403", route.method, route.path, rec.Code)
		}
	}
}

func TestProbeChecksDraftValuesWithoutSavingThem(t *testing.T) {
	f := newFixture(t, admin())
	ctx := context.Background()
	decode[ConnectionsResponse](t, f.do(t, http.MethodPut, pathConnections, UpdateConnectionsRequest{
		QBittorrent: &settings.QBittorrentConnection{URL: qbURL, APIKey: qbKey},
	}))
	saved := len(f.checks())

	failed := decode[ServiceHealthResponse](t, f.do(t, http.MethodPost, pathConnections+"/qbittorrent/probe", UpdateConnectionsRequest{
		QBittorrent: &settings.QBittorrentConnection{URL: qbURL, APIKey: "wrong-key"},
	}))
	if failed.Status != health.StatusUnhealthy || failed.Error == "" || failed.CheckedAt == nil {
		t.Errorf("probe with a wrong draft key = %+v, want UNHEALTHY with an error", failed)
	}
	stored, err := settings.QBittorrent.Get(ctx, f.store)
	if err != nil || stored.APIKey != qbKey {
		t.Errorf("stored key = %q, %v after a probe; a probe must not save", stored.APIKey, err)
	}
	if got := f.checks(); len(got) != saved {
		t.Errorf("a probe queued a check: %+v", got)
	}
	masked := decode[ServiceHealthResponse](t, f.do(t, http.MethodPost, pathConnections+"/qbittorrent/probe", UpdateConnectionsRequest{
		QBittorrent: &settings.QBittorrentConnection{URL: qbURL, APIKey: SecretMask},
	}))
	if masked.Status != health.StatusHealthy || masked.Version != probedVersion {
		t.Errorf("probe with the mask = %+v, want the stored key to pass", masked)
	}
}

func TestProbeRejectsAnInvalidOrMissingDraft(t *testing.T) {
	f := newFixture(t, admin())
	if rec := f.do(t, http.MethodPost, pathConnections+"/qbittorrent/probe", UpdateConnectionsRequest{
		QBittorrent: &settings.QBittorrentConnection{URL: "qbittorrent:8080"},
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("relative URL = %d, want 422", rec.Code)
	}
	if rec := f.do(t, http.MethodPost, pathConnections+"/qbittorrent/probe", UpdateConnectionsRequest{
		TMDB: &settings.TMDBConnection{APIKey: tmdbKey},
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("draft for another service = %d, want 422", rec.Code)
	}
	if rec := f.do(t, http.MethodPost, pathConnections+"/sonarr/probe", UpdateConnectionsRequest{}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown service = %d, want 404", rec.Code)
	}
}
