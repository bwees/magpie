package migrate_test

import (
	"context"
	"net/http"
	"testing"

	"magpie/internal/domain"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/migrate"
	"magpie/internal/platform/migrate/fakes"
)

const migrationPath = "/api/platform/migration"

func TestAnAdminRunsTheMigrationThroughTheAPI(t *testing.T) {
	h := newHarness(t)
	admin := h.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})

	admin.Put[migrate.MigrationResponse](migrationPath+"/connections", migrate.MigrationConnectRequest{App: migrate.AppSonarr, URL: "http://sonarr/", APIKey: "key"})
	admin.Put[migrate.MigrationResponse](migrationPath+"/connections", migrate.MigrationConnectRequest{App: migrate.AppRadarr, Skip: true})
	admin.Put[migrate.MigrationResponse](migrationPath+"/paths", migrate.MigrationPathsRequest{Paths: []migrate.MigrationPathRequest{{App: migrate.AppSonarr, From: tvFrom, To: tvTo}}})
	if started := admin.Post[migrate.MigrationResponse](migrationPath+"/dry-run", nil); started.Phase != migrate.PhaseDryRunning {
		t.Errorf("phase = %s after the start of the dry run", started.Phase)
	}
	h.app.Settle()

	reviewing := admin.Get[migrate.MigrationResponse](migrationPath, nil)
	if reviewing.Phase != migrate.PhaseReview || reviewing.Report == nil || reviewing.Reviews == nil || len(reviewing.Paths) != 1 || reviewing.Paths[0].Access != migrate.PathOK {
		t.Fatalf("migration = %+v, want a report and one reachable path", reviewing)
	}
	progress := h.app.Events[platformapi.MigrationProgressed]()
	if last := progress[len(progress)-1]; last.Phase != string(migrate.PhaseReview) {
		t.Errorf("last progress = %+v, want the phase REVIEW", last)
	}
	decided := admin.Post[migrate.MigrationResponse](migrationPath+"/reviews", migrate.MigrationDecisionRequest{Queue: migrate.QueueNumbering, ID: "sonarr:2", Numbering: migrate.NumberingAired})
	if decided.Reviews.Numbering[0].Decision != migrate.NumberingAired {
		t.Errorf("numbering = %+v, want the aired order", decided.Reviews.Numbering)
	}
	admin.Fails("migration_not_ready", http.MethodPost, migrationPath+"/commit", nil)
	admin.Delete[struct{}](migrationPath, nil)
	if fresh := admin.Get[migrate.MigrationResponse](migrationPath, nil); fresh.Phase != migrate.PhaseSetup || len(fresh.Sources) != 0 {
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
	connect := migrate.MigrationConnectRequest{App: migrate.AppSonarr, URL: "http://sonarr"}

	h.arr.FailNext(fakes.ArrStatus, migrate.ErrArrUnauthorized)
	if p := admin.Fails("arr_unreachable", http.MethodPut, migrationPath+"/connections", connect); p.Detail != migrate.ErrArrUnauthorized.Error() {
		t.Errorf("detail = %q, want the answer of the app", p.Detail)
	}
	h.arr.Put(migrate.ArrLibrary{App: migrate.AppSonarr, Version: "3.0.10"})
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
	if s := h.state(); s.Phase != migrate.PhaseDryRunFailed || s.Error == "" || h.arr.Called(fakes.ArrLibrary) != 0 {
		t.Fatalf("migration = %s (%s), want an interrupted dry run that the old job does not continue", s.Phase, s.Error)
	}
	h.dryRun()
}
