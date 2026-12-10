package identity_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"magpie/internal/identity"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/health"
)

const (
	pathSetupProgress = "/api/identity/setup/progress"
	pathSetupFinish   = pathSetupProgress + "/finish"
	unreachableError  = "can't reach qBittorrent: connection refused"
)

func (e *env) setStep(step identity.SetupStep, outcome identity.StepOutcome) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPut, pathSetupProgress+"/steps/"+string(step), identity.SetupStepRequest{Outcome: outcome}, e.admin)
}

func outcomeOf(t *testing.T, progress identity.SetupProgressResponse, step identity.SetupStep) identity.StepOutcome {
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

	me := decode[identity.MeResponse](t, e.do(http.MethodGet, pathMe, nil, e.admin))
	if !me.SetupInProgress {
		t.Errorf("me after setup = %+v, want setup in progress", me)
	}
	e.checker.Set(platformapi.ServiceTMDB, health.StatusHealthy, "")
	if rec := e.setStep(identity.StepTMDB, identity.OutcomeDone); rec.Code != http.StatusOK {
		t.Fatalf("TMDB done = %d: %s", rec.Code, rec.Body)
	}

	progress := decode[identity.SetupProgressResponse](t, e.do(http.MethodGet, pathSetupProgress, nil, e.admin))
	if !progress.Active {
		t.Errorf("progress = %+v, want active", progress)
	}
	if got := outcomeOf(t, progress, identity.StepLocalAdmin); got != identity.OutcomeDone {
		t.Errorf("local admin = %s, want DONE", got)
	}
	if got := outcomeOf(t, progress, identity.StepTMDB); got != identity.OutcomeDone {
		t.Errorf("TMDB = %s, want DONE", got)
	}
	if got := outcomeOf(t, progress, identity.StepProwlarr); got != identity.OutcomePending {
		t.Errorf("Prowlarr = %s, want PENDING", got)
	}
}

func TestARequiredConnectionMustPassItsCheck(t *testing.T) {
	e := newEnv(t)
	e.checker.Set(platformapi.ServiceQBittorrent, health.StatusUnhealthy, unreachableError)

	rec := e.setStep(identity.StepQBittorrent, identity.OutcomeDone)
	if rec.Code != http.StatusUnprocessableEntity || problemType(t, rec) != string(identity.TypeSetupStepBlocked) {
		t.Errorf("unhealthy qBittorrent done = %d, want 422 step blocked", rec.Code)
	}
	if rec := e.setStep(identity.StepQBittorrent, identity.OutcomeSkipped); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("skip a required step = %d, want 422", rec.Code)
	}
	if rec := e.setStep(identity.StepProwlarr, identity.OutcomeSkipped); rec.Code != http.StatusOK {
		t.Errorf("skip an optional step = %d, want 200", rec.Code)
	}

	e.checker.Set(platformapi.ServiceQBittorrent, health.StatusHealthy, "")
	progress := decode[identity.SetupProgressResponse](t, e.setStep(identity.StepQBittorrent, identity.OutcomeDone))
	if got := outcomeOf(t, progress, identity.StepQBittorrent); got != identity.OutcomeDone {
		t.Errorf("qBittorrent = %s after a passing check, want DONE", got)
	}
}

func TestTheLibraryStepNeedsARootFolder(t *testing.T) {
	e := newEnv(t)
	e.folders.Set(false)

	rec := e.setStep(identity.StepLibraryFolders, identity.OutcomeDone)
	if rec.Code != http.StatusUnprocessableEntity || problemType(t, rec) != string(identity.TypeSetupStepBlocked) {
		t.Errorf("library step with no root folder = %d, want 422 step blocked", rec.Code)
	}

	e.folders.Set(true)
	progress := decode[identity.SetupProgressResponse](t, e.setStep(identity.StepLibraryFolders, identity.OutcomeDone))
	if got := outcomeOf(t, progress, identity.StepLibraryFolders); got != identity.OutcomeDone {
		t.Errorf("library step = %s with a root folder, want DONE", got)
	}
}

func TestFinishNeedsEveryRequiredStep(t *testing.T) {
	e := newEnv(t)
	e.folders.Set(true)
	if rec := e.do(http.MethodPost, pathSetupFinish, nil, e.admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("finish with required steps open = %d, want 422", rec.Code)
	}

	e.checker.Set(platformapi.ServiceTMDB, health.StatusHealthy, "")
	e.checker.Set(platformapi.ServiceQBittorrent, health.StatusHealthy, "")
	for _, step := range []identity.SetupStep{identity.StepTMDB, identity.StepQBittorrent, identity.StepLibraryFolders} {
		if rec := e.setStep(step, identity.OutcomeDone); rec.Code != http.StatusOK {
			t.Fatalf("%s done = %d: %s", step, rec.Code, rec.Body)
		}
	}
	if rec := e.do(http.MethodPost, pathSetupFinish, nil, e.admin); rec.Code != http.StatusOK {
		t.Fatalf("finish = %d: %s", rec.Code, rec.Body)
	}

	if me := decode[identity.MeResponse](t, e.do(http.MethodGet, pathMe, nil, e.admin)); me.SetupInProgress {
		t.Errorf("me after finish = %+v, want setup done", me)
	}
	if rec := e.setStep(identity.StepJellyfin, identity.OutcomeSkipped); rec.Code != http.StatusConflict {
		t.Errorf("change a step after finish = %d, want 409", rec.Code)
	}
}
