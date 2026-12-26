package arrimport_test

import (
	"context"
	"net/http"
	"testing"

	"magpie/internal/arrimport"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
)

const migrationPath = "/api/platform/migration"

func TestAnAdminRunsTheMigrationThroughTheAPI(t *testing.T) {
	h := newHarness(t)
	admin := h.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})

	admin.Put[dtos.MigrationResponse](migrationPath+"/connections", dtos.MigrationConnectRequest{App: arrimport.AppSonarr, URL: "http://sonarr/", APIKey: "key"})
	admin.Put[dtos.MigrationResponse](migrationPath+"/connections", dtos.MigrationConnectRequest{App: arrimport.AppRadarr, Skip: true})
	admin.Put[dtos.MigrationResponse](migrationPath+"/paths", dtos.MigrationPathsRequest{Paths: []dtos.MigrationPathRequest{{App: arrimport.AppSonarr, From: tvFrom, To: tvTo}}})
	if started := admin.Post[dtos.MigrationResponse](migrationPath+"/dry-run", nil); started.Phase != arrimport.PhaseDryRunning {
		t.Errorf("phase = %s after the start of the dry run", started.Phase)
	}
	h.app.Settle()

	reviewing := admin.Get[dtos.MigrationResponse](migrationPath, nil)
	if reviewing.Phase != arrimport.PhaseReview || reviewing.Report == nil || reviewing.Reviews == nil || len(reviewing.Paths) != 1 || reviewing.Paths[0].Access != arrimport.PathOK {
		t.Fatalf("migration = %+v, want a report and one reachable path", reviewing)
	}
	progress := h.app.Events[events.MigrationProgressed]()
	if last := progress[len(progress)-1]; last.Phase != string(arrimport.PhaseReview) {
		t.Errorf("last progress = %+v, want the phase REVIEW", last)
	}
	decided := admin.Post[dtos.MigrationResponse](migrationPath+"/reviews", dtos.MigrationDecisionRequest{Queue: arrimport.QueueNumbering, ID: "sonarr:2", Numbering: arrimport.NumberingAired})
	if decided.Reviews.Numbering[0].Decision != arrimport.NumberingAired {
		t.Errorf("numbering = %+v, want the aired order", decided.Reviews.Numbering)
	}
	admin.Fails("migration_not_ready", http.MethodPost, migrationPath+"/commit", nil)
	admin.Delete[struct{}](migrationPath, nil)
	if fresh := admin.Get[dtos.MigrationResponse](migrationPath, nil); fresh.Phase != arrimport.PhaseSetup || len(fresh.Sources) != 0 {
		t.Errorf("migration = %+v after the reset", fresh)
	}
}

func TestTheMigrationIsAdminOnly(t *testing.T) {
	h := newHarness(t)
	requester := h.app.As(domain.Principal{User: domain.NewID[domain.UserID]()})
	requester.Fails("permission_missing", http.MethodGet, migrationPath, nil)
	requester.Fails("permission_missing", http.MethodPost, migrationPath+"/commit", nil)
}

func TestAnAdminSeesWhyAnAppRefusesTheConnection(t *testing.T) {
	h := newHarness(t)
	admin := h.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})
	connect := dtos.MigrationConnectRequest{App: arrimport.AppSonarr, URL: "http://sonarr"}

	h.arr.FailNext(fakes.ArrStatus, arrimport.ErrArrUnauthorized)
	if p := admin.Fails("arr_unreachable", http.MethodPut, migrationPath+"/connections", connect); p.Detail != arrimport.ErrArrUnauthorized.Error() {
		t.Errorf("detail = %q, want the answer of the app", p.Detail)
	}
	h.arr.Put(arrimport.ArrLibrary{App: arrimport.AppSonarr, Version: "3.0.10"})
	admin.Fails("unsupported_version", http.MethodPut, migrationPath+"/connections", connect)
}

func TestARunThatARestartStoppedCanStartAgain(t *testing.T) {
	h := newHarness(t)
	h.connect()
	// The transaction holds the job back until the restart is over, as a database keeps it.
	err := h.app.DB().Write(context.Background(), func(ctx context.Context) error {
		if _, err := h.service.StartDryRun(ctx); err != nil {
			return err
		}
		return h.service.OnStart(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	h.app.Settle()
	if s := h.state(); s.Phase != arrimport.PhaseDryRunFailed || s.Error == "" || h.arr.Called(fakes.ArrLibrary) != 0 {
		t.Fatalf("migration = %s (%s), want an interrupted dry run that the old job does not continue", s.Phase, s.Error)
	}
	h.dryRun()
}
