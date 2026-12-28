package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/database/databasetest"
	"magpie/internal/providers"
	"magpie/internal/settings"
)

const (
	testAPIKey     = "recorded-jellyfin-key"
	fixtureDir     = "testdata/health"
	fixture12      = "system_info_12.json"
	fixture1011    = "system_info_10_11.json"
	embyTokenParam = "X-Emby-Token"
	apiKeyParam    = "api_key"
)

// recordedJellyfin answers only the MediaBrowser Token header, like Jellyfin 12.
func recordedJellyfin(t *testing.T, fixture string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(embyTokenParam) != "" || r.URL.Query().Has(apiKeyParam) {
			t.Errorf("request used a legacy token: %v %v", r.Header, r.URL)
		}
		if r.Header.Get(authorizationHeader) != fmt.Sprintf(tokenAuthorization, testAPIKey) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != pathSystemInfo {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, err := os.ReadFile(filepath.Join(fixtureDir, fixture))
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

type boundProbe struct {
	probe *HealthProbe
	conns settings.Connections
}

func (b boundProbe) Probe(ctx context.Context) (providers.Result, error) {
	return b.probe.Probe(ctx, b.conns)
}

func newProbe(t *testing.T, conn settings.JellyfinConnection) boundProbe {
	t.Helper()
	return boundProbe{probe: NewHealthProbe(), conns: settings.Connections{Jellyfin: conn}}
}

func newStore(t *testing.T, conn settings.JellyfinConnection) *settings.Store {
	t.Helper()
	store := settings.NewStore(databasetest.Open(t))
	if err := settings.Jellyfin.Set(context.Background(), store, conn); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestProbeReportsJellyfin12(t *testing.T) {
	server := recordedJellyfin(t, fixture12)
	result, err := newProbe(t, settings.JellyfinConnection{URL: server.URL, APIKey: testAPIKey}).Probe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != "12.0.1" || result.Detail != "Living room" {
		t.Errorf("result = %+v", result)
	}
}

func TestProbeRejectsJellyfinOlderThan12(t *testing.T) {
	server := recordedJellyfin(t, fixture1011)
	_, err := newProbe(t, settings.JellyfinConnection{URL: server.URL, APIKey: testAPIKey}).Probe(context.Background())
	if err == nil || !strings.Contains(err.Error(), "10.11.2") {
		t.Errorf("err = %v, want a too-old error", err)
	}
}

func TestProbeReportsARejectedKey(t *testing.T) {
	server := recordedJellyfin(t, fixture12)
	_, err := newProbe(t, settings.JellyfinConnection{URL: server.URL, APIKey: "wrong"}).Probe(context.Background())
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Errorf("err = %v, want a rejected-key error", err)
	}
}

func TestProbeWithoutCredentialsIsNotConfigured(t *testing.T) {
	if _, err := newProbe(t, settings.JellyfinConnection{}).Probe(context.Background()); !errors.Is(err, providers.ErrNotConfigured) {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}

func TestAccessReadsTheServerAndItsUsers(t *testing.T) {
	const (
		userID = "a1b2c3d4e5f60718293a4b5c6d7e8f90"
		// answer fits a user and a server.
		answer = `{"Id":"` + userID + `","Name":"alice","Policy":{"IsDisabled":true}}`
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(authorizationHeader) != fmt.Sprintf(tokenAuthorization, testAPIKey) || (r.URL.Path != pathUser+userID && r.URL.Path != pathSystemInfo) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	access := NewAccess(newStore(t, settings.JellyfinConnection{URL: server.URL, APIKey: testAPIKey}))

	if user, err := access.User(t.Context(), userID); err != nil || user != (clients.JellyfinUser{ID: userID, Name: "alice", IsDisabled: true}) {
		t.Errorf("user = %+v, %v", user, err)
	}
	if id, err := access.ServerID(t.Context()); err != nil || id != userID {
		t.Errorf("server = %q, %v", id, err)
	}
	if _, err := access.User(t.Context(), "nobody"); !errors.Is(err, clients.ErrIdentityJellyfinUnavailable) {
		t.Errorf("unknown user = %v, want unavailable", err)
	}
}
