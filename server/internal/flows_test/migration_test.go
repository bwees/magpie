package flows_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"magpie/internal/platform/migrate"

	"github.com/bwees/gusset"
)

const migrationPath = "/api/platform/migration"

// sonarrAt answers system/status as the given Sonarr version and lists one root folder.
func sonarrAt(t *testing.T, version string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/system/status":
			_ = json.NewEncoder(w).Encode(map[string]string{"appName": "Sonarr", "version": version})
		case "/api/v3/rootfolder":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "path": "/tv"}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestTheImportWizardConnectsSonarr4AndRefusesSonarr3(t *testing.T) {
	h := boot(t)
	h.signInAsAdmin()

	state := h.admin.Get[migrate.MigrationResponse](migrationPath, nil)
	if state.Phase != migrate.PhaseSetup || state.CanCommit {
		t.Fatalf("state = %+v, want SETUP", state)
	}

	old := migrate.MigrationConnectRequest{App: migrate.AppSonarr, URL: sonarrAt(t, "3.0.10.1567"), APIKey: "key"}
	h.send[gusset.None](h.admin, http.StatusUnprocessableEntity, http.MethodPut, migrationPath+"/connections", old)

	current := migrate.MigrationConnectRequest{App: migrate.AppSonarr, URL: sonarrAt(t, "4.0.20.3014"), APIKey: "key"}
	state = h.send[migrate.MigrationResponse](h.admin, http.StatusOK, http.MethodPut, migrationPath+"/connections", current)
	if len(state.Sources) != 1 || state.Sources[0].Version != "4.0.20.3014" || len(state.Paths) != 1 || state.Paths[0].From != "/tv" {
		t.Fatalf("state = %+v, want Sonarr 4 connected with its /tv root to map", state)
	}
	h.send[gusset.None](h.admin, http.StatusConflict, http.MethodPost, migrationPath+"/commit", nil)
}
