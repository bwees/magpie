package identity_test

import (
	"net/http"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"
)

const (
	pathSetupProgress = "/api/identity/setup/progress"
	pathSetupFinish   = pathSetupProgress + "/finish"
	unreachableError  = "can't reach qBittorrent: connection refused"
)

func outcomeOf(t *testing.T, progress dtos.SetupProgressResponse, step domain.SetupStep) domain.StepOutcome {
	t.Helper()
	for _, s := range progress.Steps {
		if s.Step == step {
			return s.Outcome
		}
	}
	t.Fatalf("no step %s in %+v", step, progress.Steps)
	return ""
}

func TestSetupProgressSurvivesAReload(t *testing.T) {
	e := newEnv(t)

	me := decode[dtos.MeResponse](t, e.do(http.MethodGet, pathMe, nil, e.admin))
	if !me.SetupInProgress {
		t.Errorf("me after setup = %+v, want setup in progress", me)
	}
	e.checker.Set(domain.ServiceTMDB, domain.StatusHealthy, "")
	if rec := e.setStep(domain.StepTMDB, domain.OutcomeDone); rec.Code != http.StatusOK {
		t.Fatalf("TMDB done = %d: %s", rec.Code, rec.Body)
	}

	progress := decode[dtos.SetupProgressResponse](t, e.do(http.MethodGet, pathSetupProgress, nil, e.admin))
	if !progress.Active {
		t.Errorf("progress = %+v, want active", progress)
	}
	if got := outcomeOf(t, progress, domain.StepLocalAdmin); got != domain.OutcomeDone {
		t.Errorf("local admin = %s, want DONE", got)
	}
	if got := outcomeOf(t, progress, domain.StepTMDB); got != domain.OutcomeDone {
		t.Errorf("TMDB = %s, want DONE", got)
	}
	if got := outcomeOf(t, progress, domain.StepProwlarr); got != domain.OutcomePending {
		t.Errorf("Prowlarr = %s, want PENDING", got)
	}
}

func TestARequiredConnectionMustPassItsCheck(t *testing.T) {
	e := newEnv(t)
	e.checker.Set(domain.ServiceQBittorrent, domain.StatusUnhealthy, unreachableError)

	rec := e.setStep(domain.StepQBittorrent, domain.OutcomeDone)
	if rec.Code != http.StatusUnprocessableEntity || problemCode(t, rec) != services.ErrStepBlocked.Code {
		t.Errorf("unhealthy qBittorrent done = %d, want 422 step blocked", rec.Code)
	}
	if rec := e.setStep(domain.StepQBittorrent, domain.OutcomeSkipped); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("skip a required step = %d, want 422", rec.Code)
	}
	if rec := e.setStep(domain.StepProwlarr, domain.OutcomeSkipped); rec.Code != http.StatusOK {
		t.Errorf("skip an optional step = %d, want 200", rec.Code)
	}

	e.checker.Set(domain.ServiceQBittorrent, domain.StatusHealthy, "")
	progress := decode[dtos.SetupProgressResponse](t, e.setStep(domain.StepQBittorrent, domain.OutcomeDone))
	if got := outcomeOf(t, progress, domain.StepQBittorrent); got != domain.OutcomeDone {
		t.Errorf("qBittorrent = %s after a passing check, want DONE", got)
	}
}

func TestTheLibraryStepNeedsARootFolder(t *testing.T) {
	e := newEnv(t)

	rec := e.setStep(domain.StepLibraryFolders, domain.OutcomeDone)
	if rec.Code != http.StatusUnprocessableEntity || problemCode(t, rec) != services.ErrStepBlocked.Code {
		t.Errorf("library step with no root folder = %d, want 422 step blocked", rec.Code)
	}

	e.addRootFolder()
	progress := decode[dtos.SetupProgressResponse](t, e.setStep(domain.StepLibraryFolders, domain.OutcomeDone))
	if got := outcomeOf(t, progress, domain.StepLibraryFolders); got != domain.OutcomeDone {
		t.Errorf("library step = %s with a root folder, want DONE", got)
	}
}

func TestFinishNeedsEveryRequiredStep(t *testing.T) {
	e := newEnv(t)
	e.addRootFolder()
	if rec := e.do(http.MethodPost, pathSetupFinish, nil, e.admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("finish with required steps open = %d, want 422", rec.Code)
	}

	e.checker.Set(domain.ServiceTMDB, domain.StatusHealthy, "")
	e.checker.Set(domain.ServiceQBittorrent, domain.StatusHealthy, "")
	for _, step := range []domain.SetupStep{domain.StepTMDB, domain.StepQBittorrent, domain.StepLibraryFolders} {
		if rec := e.setStep(step, domain.OutcomeDone); rec.Code != http.StatusOK {
			t.Fatalf("%s done = %d: %s", step, rec.Code, rec.Body)
		}
	}
	if rec := e.do(http.MethodPost, pathSetupFinish, nil, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("finish = %d: %s", rec.Code, rec.Body)
	}

	if me := decode[dtos.MeResponse](t, e.do(http.MethodGet, pathMe, nil, e.admin)); me.SetupInProgress {
		t.Errorf("me after finish = %+v, want setup done", me)
	}
	if rec := e.setStep(domain.StepJellyfin, domain.OutcomeSkipped); rec.Code != http.StatusConflict {
		t.Errorf("change a step after finish = %d, want 409", rec.Code)
	}
}
