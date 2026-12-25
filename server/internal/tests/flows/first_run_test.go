package flows_test

import (
	"context"
	"net/http"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/settings"
)

const (
	mePath          = "/api/identity/me"
	backupsPath     = "/api/platform/backups"
	connectionsPath = "/api/platform/connections"
)

func TestFirstRunGatesTheAPIUntilTheLocalAdminExists(t *testing.T) {
	h := boot(t)
	for _, path := range []string{mePath, backupsPath} {
		h.admin.Fails("setup_required", http.MethodGet, path, nil)
	}

	h.signInAsAdmin()
	for _, path := range []string{mePath, backupsPath, connectionsPath} {
		h.send[any](h.admin, http.StatusOK, http.MethodGet, path, nil)
	}

	tested := h.send[dtos.ServiceHealthResponse](h.admin, http.StatusOK, http.MethodPost, connectionsPath+"/tmdb/probe",
		dtos.UpdateConnectionsRequest{TMDB: &settings.TMDBConnection{}})
	if tested.Status != domain.StatusNotConfigured {
		t.Errorf("unconfigured TMDB probes as %s, want %s", tested.Status, domain.StatusNotConfigured)
	}

	admins, err := h.Get[*repositories.UserRepository]().Admins(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(admins) != 1 || !admins[0].LocalAdmin {
		t.Errorf("admins = %+v, want the local admin", admins)
	}
}
