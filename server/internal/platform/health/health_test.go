package health

import (
	"context"
	"errors"
	"slices"
	"testing"

	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

const testVersion = "5.2.1"

var errRefused = errors.New("connection refused")

type scriptedProbe struct {
	service platformapi.Service
	result  Result
	err     error
}

func (p *scriptedProbe) Service() platformapi.Service { return p.service }

func (p *scriptedProbe) Probe(context.Context, settings.Connections) (Result, error) {
	return p.result, p.err
}

// newChecker starts the application, which probes each service one time.
func newChecker(t *testing.T, probes ...Probe) (*Checker, *apptest.App) {
	t.Helper()
	a := apptest.New(t, []db.MigrationSet{}, NewChecker, apptest.Value(append(Probes{}, probes...)))
	a.Settle()
	return a.Get[*Checker](), a
}

func TestServiceHealthChangedIsPublishedOnlyWhenHealthFlips(t *testing.T) {
	probe := &scriptedProbe{service: platformapi.ServiceQBittorrent}
	checker, a := newChecker(t, probe)
	ctx := context.Background()

	steps := []struct {
		name   string
		result Result
		err    error
		want   HealthStatus
	}{
		{"first healthy probe", Result{Version: testVersion}, nil, StatusHealthy},
		{"still healthy", Result{Version: testVersion}, nil, StatusHealthy},
		{"goes down", Result{}, errRefused, StatusUnhealthy},
		{"still down", Result{}, errRefused, StatusUnhealthy},
		{"recovers", Result{Version: testVersion}, nil, StatusHealthy},
		{"credentials removed", Result{}, ErrNotConfigured, StatusNotConfigured},
	}
	for _, step := range steps {
		probe.result, probe.err = step.result, step.err
		check, err := checker.Check(ctx, probe.service)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if check.Status != step.want {
			t.Errorf("%s: status = %s, want %s", step.name, check.Status, step.want)
		}
	}

	want := []platformapi.ServiceHealthChanged{
		{Service: platformapi.ServiceQBittorrent, Healthy: false, Error: errRefused.Error()},
		{Service: platformapi.ServiceQBittorrent, Healthy: true},
	}
	if got := a.Events[platformapi.ServiceHealthChanged](); !slices.Equal(got, want) {
		t.Errorf("published %+v, want %+v", got, want)
	}
}

func TestAFlipIsDetectedAcrossRestarts(t *testing.T) {
	probe := &scriptedProbe{service: platformapi.ServiceJellyfin, err: errRefused}
	checker, a := newChecker(t, probe)
	ctx := context.Background()
	if _, err := checker.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}

	restarted := NewChecker(a.DB(), a.Get[*gusset.Events](), a.Get[*settings.Store](), a.Get[*gusset.Clock](), Probes{probe})
	if _, err := restarted.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}
	if got := a.Events[platformapi.ServiceHealthChanged](); len(got) != 1 {
		t.Errorf("published %d events for one outage across a restart, want 1", len(got))
	}
}

func TestLatestListsEveryServiceInOrder(t *testing.T) {
	probe := &scriptedProbe{service: platformapi.ServiceProwlarr, result: Result{Version: testVersion, Detail: "18 indexers"}}
	checker, _ := newChecker(t, probe)
	ctx := context.Background()
	if _, err := checker.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}

	checks, err := checker.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != len(Services) {
		t.Fatalf("got %d checks, want %d", len(checks), len(Services))
	}
	for i, check := range checks {
		if check.Service != Services[i] {
			t.Errorf("check %d is %s, want %s", i, check.Service, Services[i])
		}
		wantStatus := StatusUnknown
		if check.Service == probe.service {
			wantStatus = StatusHealthy
		}
		if check.Status != wantStatus {
			t.Errorf("%s status = %s, want %s", check.Service, check.Status, wantStatus)
		}
	}
}

func TestCheckRejectsAServiceWithoutAProbe(t *testing.T) {
	checker, _ := newChecker(t)
	if _, err := checker.Check(context.Background(), platformapi.ServiceTMDB); !errors.Is(err, ErrUnknownService) {
		t.Errorf("err = %v, want ErrUnknownService", err)
	}
}

func TestProbeDraftRecordsAndPublishesNothing(t *testing.T) {
	probe := &scriptedProbe{service: platformapi.ServiceProwlarr}
	checker, a := newChecker(t, probe)
	ctx := context.Background()
	before, err := checker.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	probe.err = errRefused

	check, err := checker.ProbeDraft(ctx, probe.service, settings.Connections{})
	if err != nil {
		t.Fatal(err)
	}
	if check.Status != StatusUnhealthy || check.Error != errRefused.Error() {
		t.Errorf("draft check = %+v, want UNHEALTHY with the probe error", check)
	}
	if after, err := checker.Latest(ctx); err != nil || !slices.Equal(after, before) {
		t.Errorf("status = %+v, %v after a draft probe, want %+v", after, err, before)
	}
	if got := a.Events[platformapi.ServiceHealthChanged](); len(got) != 0 {
		t.Errorf("a draft probe published %+v", got)
	}
}
