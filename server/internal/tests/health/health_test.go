package health_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

const testVersion = "5.2.1"

var errRefused = errors.New("connection refused")

type scriptedProbe struct {
	service domain.ExternalService
	result  providers.Result
	err     error
}

func (p *scriptedProbe) Service() domain.ExternalService { return p.service }

func (p *scriptedProbe) Probe(context.Context, settings.Connections) (providers.Result, error) {
	return p.result, p.err
}

// newChecker starts the application, which probes each service one time.
func newChecker(t *testing.T, probes ...providers.Probe) (*providers.HealthChecker, *apptest.App) {
	t.Helper()
	a := apptest.New(t, providers.NewHealthChecker, apptest.Value(append(providers.Probes{}, probes...)), fakes.NewTMDB)
	a.Settle()
	return a.Get[*providers.HealthChecker](), a
}

func TestServiceHealthChangedIsPublishedOnlyWhenHealthFlips(t *testing.T) {
	probe := &scriptedProbe{service: domain.ServiceQBittorrent}
	checker, a := newChecker(t, probe)
	ctx := context.Background()

	steps := []struct {
		name   string
		result providers.Result
		err    error
		want   domain.HealthStatus
	}{
		{"first healthy probe", providers.Result{Version: testVersion}, nil, domain.StatusHealthy},
		{"still healthy", providers.Result{Version: testVersion}, nil, domain.StatusHealthy},
		{"goes down", providers.Result{}, errRefused, domain.StatusUnhealthy},
		{"still down", providers.Result{}, errRefused, domain.StatusUnhealthy},
		{"recovers", providers.Result{Version: testVersion}, nil, domain.StatusHealthy},
		{"credentials removed", providers.Result{}, providers.ErrNotConfigured, domain.StatusNotConfigured},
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

	want := []events.ServiceHealthChanged{
		{Service: domain.ServiceQBittorrent, Healthy: false, Error: errRefused.Error()},
		{Service: domain.ServiceQBittorrent, Healthy: true},
	}
	if got := a.Events[events.ServiceHealthChanged](); !slices.Equal(got, want) {
		t.Errorf("published %+v, want %+v", got, want)
	}
}

func TestAFlipIsDetectedAcrossRestarts(t *testing.T) {
	probe := &scriptedProbe{service: domain.ServiceJellyfin, err: errRefused}
	checker, a := newChecker(t, probe)
	ctx := context.Background()
	if _, err := checker.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}

	restarted := providers.NewHealthChecker(a.DB(), a.Get[*gusset.Events](), a.Get[*settings.Store](), a.Get[*gusset.Clock](), providers.Probes{probe})
	if _, err := restarted.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}
	if got := a.Events[events.ServiceHealthChanged](); len(got) != 1 {
		t.Errorf("published %d events for one outage across a restart, want 1", len(got))
	}
}

func TestLatestListsEveryServiceInOrder(t *testing.T) {
	probe := &scriptedProbe{service: domain.ServiceProwlarr, result: providers.Result{Version: testVersion, Detail: "18 indexers"}}
	checker, _ := newChecker(t, probe)
	ctx := context.Background()
	if _, err := checker.Check(ctx, probe.service); err != nil {
		t.Fatal(err)
	}

	checks, err := checker.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != len(providers.Services) {
		t.Fatalf("got %d checks, want %d", len(checks), len(providers.Services))
	}
	for i, check := range checks {
		if check.Service != providers.Services[i] {
			t.Errorf("check %d is %s, want %s", i, check.Service, providers.Services[i])
		}
		wantStatus := domain.StatusUnknown
		if check.Service == probe.service {
			wantStatus = domain.StatusHealthy
		}
		if check.Status != wantStatus {
			t.Errorf("%s status = %s, want %s", check.Service, check.Status, wantStatus)
		}
	}
}

func TestCheckRejectsAServiceWithoutAProbe(t *testing.T) {
	checker, _ := newChecker(t)
	if _, err := checker.Check(context.Background(), domain.ServiceTMDB); !errors.Is(err, providers.ErrUnknownService) {
		t.Errorf("err = %v, want ErrUnknownService", err)
	}
}

func TestProbeDraftRecordsAndPublishesNothing(t *testing.T) {
	probe := &scriptedProbe{service: domain.ServiceProwlarr}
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
	if check.Status != domain.StatusUnhealthy || check.Error != errRefused.Error() {
		t.Errorf("draft check = %+v, want UNHEALTHY with the probe error", check)
	}
	if after, err := checker.Latest(ctx); err != nil || !slices.Equal(after, before) {
		t.Errorf("status = %+v, %v after a draft probe, want %+v", after, err, before)
	}
	if got := a.Events[events.ServiceHealthChanged](); len(got) != 0 {
		t.Errorf("a draft probe published %+v", got)
	}
}
