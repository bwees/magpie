package services

import (
	"context"
	"maps"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrSetupNotActive = apperr.New(apperr.KindConflict, "setup_not_active", "setup is already finished")
	ErrStepBlocked    = apperr.New(apperr.KindInvalid, "setup_step_blocked", "the step cannot be done now")
)

// ConnectionChecker probes the stored config of one external service.
type ConnectionChecker interface {
	Check(ctx context.Context, service domain.ExternalService) (domain.HealthCheck, error)
}

// SetupProgress is the stored wizard state. Active is true from admin creation until the admin finishes.
type SetupProgress struct {
	Active   bool                                    `json:"active"`
	Outcomes map[domain.SetupStep]domain.StepOutcome `json:"outcomes"`
}

// Outcome is the step's outcome, PENDING when the admin has not done or skipped it.
func (p SetupProgress) Outcome(step domain.SetupStep) domain.StepOutcome {
	if outcome, ok := p.Outcomes[step]; ok {
		return outcome
	}
	return domain.OutcomePending
}

// setupProgressKey is absent on an install set up before Magpie stored the wizard state, so it reads inactive.
var setupProgressKey = settings.NewKey(owner.Identity, "setupProgress", SetupProgress{})

func startedSetup() SetupProgress {
	return SetupProgress{Active: true, Outcomes: map[domain.SetupStep]domain.StepOutcome{domain.StepLocalAdmin: domain.OutcomeDone}}
}

type SetupService struct {
	*Base
	checker ConnectionChecker
}

func NewSetupService(base *Base, checker ConnectionChecker) *SetupService {
	return &SetupService{Base: base, checker: checker}
}

func (s *SetupService) Progress(ctx context.Context) (SetupProgress, error) {
	return setupProgressKey.Get(ctx, s.settings)
}

// SetStep records the outcome of one step. A required step cannot be skipped, and a step with a connection
// is done only when the stored connection passes a check now.
func (s *SetupService) SetStep(ctx context.Context, step domain.SetupStep, outcome domain.StepOutcome) (SetupProgress, error) {
	i := slices.IndexFunc(domain.SetupSteps, func(spec domain.SetupStepSpec) bool { return spec.Step == step })
	if i < 0 {
		return SetupProgress{}, apperr.NotFound("no setup step %s", step)
	}
	spec := domain.SetupSteps[i]
	if outcome != domain.OutcomeDone && outcome != domain.OutcomeSkipped {
		return SetupProgress{}, apperr.InvalidField("outcome", "must be DONE or SKIPPED")
	}
	if outcome == domain.OutcomeSkipped && spec.Required {
		return SetupProgress{}, ErrStepBlocked.With("a required step cannot be skipped")
	}
	progress, err := s.Progress(ctx)
	if err != nil {
		return SetupProgress{}, err
	}
	if !progress.Active {
		return SetupProgress{}, ErrSetupNotActive
	}
	if outcome == domain.OutcomeDone {
		if err := s.checkDone(ctx, spec); err != nil {
			return SetupProgress{}, err
		}
	}
	next := SetupProgress{Active: true, Outcomes: maps.Clone(progress.Outcomes)}
	if next.Outcomes == nil {
		next.Outcomes = map[domain.SetupStep]domain.StepOutcome{}
	}
	if outcome == domain.OutcomeSkipped && next.Outcome(step) == domain.OutcomeDone {
		return progress, nil
	}
	next.Outcomes[step] = outcome
	return next, setupProgressKey.Set(ctx, s.settings, next)
}

// Finish ends the wizard once every required step is done.
func (s *SetupService) Finish(ctx context.Context) (SetupProgress, error) {
	progress, err := s.Progress(ctx)
	if err != nil {
		return SetupProgress{}, err
	}
	if !progress.Active {
		return SetupProgress{}, ErrSetupNotActive
	}
	for _, spec := range domain.SetupSteps {
		if spec.Required && progress.Outcome(spec.Step) != domain.OutcomeDone {
			return SetupProgress{}, ErrStepBlocked.With("required steps are not done: %s", spec.Step)
		}
	}
	progress.Active = false
	return progress, setupProgressKey.Set(ctx, s.settings, progress)
}

// checkDone returns why the step cannot be done now, or nil.
func (s *SetupService) checkDone(ctx context.Context, spec domain.SetupStepSpec) error {
	if spec.Connection != "" {
		check, err := s.checker.Check(ctx, spec.Connection)
		if err != nil {
			return err
		}
		if check.Status != domain.StatusHealthy {
			return ErrStepBlocked.With("the connection check did not pass: %s", checkProblem(check))
		}
	}
	if spec.NeedsRootFolder {
		exists, err := s.library.HasRootFolder(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return ErrStepBlocked.With("add a root folder first")
		}
	}
	return nil
}

func checkProblem(check domain.HealthCheck) string {
	if check.Status == domain.StatusNotConfigured {
		return "the connection is not set up"
	}
	return check.Error
}
