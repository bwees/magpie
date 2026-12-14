package identity

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/health"
	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"
)

// SetupStep is one step of the first-run wizard, in the order the wizard shows them.
type SetupStep string

const (
	StepLocalAdmin      SetupStep = "LOCAL_ADMIN"
	StepTMDB            SetupStep = "TMDB"
	StepQBittorrent     SetupStep = "QBITTORRENT"
	StepProwlarr        SetupStep = "PROWLARR"
	StepJellyfin        SetupStep = "JELLYFIN"
	StepLibraryFolders  SetupStep = "LIBRARY_FOLDERS"
	StepQualityPreset   SetupStep = "QUALITY_PRESET"
	StepWantedLanguages SetupStep = "WANTED_LANGUAGES"
	StepOpenSubtitles   SetupStep = "OPENSUBTITLES"
	StepArrImport       SetupStep = "ARR_IMPORT"
)

// StepOutcome is what the admin did with a step.
type StepOutcome string

const (
	OutcomePending StepOutcome = "PENDING"
	OutcomeDone    StepOutcome = "DONE"
	OutcomeSkipped StepOutcome = "SKIPPED"
)

var (
	ErrSetupNotActive  = errors.New("identity: setup is not in progress")
	ErrUnknownStep     = errors.New("identity: no setup step with that name")
	ErrInvalidOutcome  = errors.New("identity: a step can only be marked DONE or SKIPPED")
	ErrStepRequired    = errors.New("identity: a required step cannot be skipped")
	ErrConnectionCheck = errors.New("identity: the connection check did not pass")
	ErrStepsOpen       = errors.New("identity: required steps are not done")
	ErrNoRootFolder    = errors.New("identity: add a root folder first")
)

// ConnectionChecker probes the stored config of one external service.
type ConnectionChecker interface {
	Check(ctx context.Context, service platformapi.Service) (health.Check, error)
}

// RootFolderChecker says whether Library has a root folder to import into.
type RootFolderChecker interface {
	HasRootFolder(ctx context.Context) (bool, error)
}

// SetupStepSpec says whether a step is required, and what must be true for it to be done.
type SetupStepSpec struct {
	Step     SetupStep
	Required bool
	// Connection is the service whose stored config must pass a check before the step is done. Empty for none.
	Connection platformapi.Service
	// NeedsRootFolder means the step is done only when Library has a root folder.
	NeedsRootFolder bool
}

// SetupSteps lists every wizard step in order.
var SetupSteps = []SetupStepSpec{
	{Step: StepLocalAdmin, Required: true},
	{Step: StepTMDB, Required: true, Connection: platformapi.ServiceTMDB},
	{Step: StepQBittorrent, Required: true, Connection: platformapi.ServiceQBittorrent},
	{Step: StepProwlarr},
	{Step: StepJellyfin},
	{Step: StepLibraryFolders, Required: true, NeedsRootFolder: true},
	{Step: StepQualityPreset},
	{Step: StepWantedLanguages},
	{Step: StepOpenSubtitles},
	{Step: StepArrImport},
}

// SetupProgress is the stored wizard state. Active is true from admin creation until the admin finishes.
type SetupProgress struct {
	Active   bool                      `json:"active"`
	Outcomes map[SetupStep]StepOutcome `json:"outcomes"`
}

// Outcome is the step's outcome, PENDING when the admin has not done or skipped it.
func (p SetupProgress) Outcome(step SetupStep) StepOutcome {
	if outcome, ok := p.Outcomes[step]; ok {
		return outcome
	}
	return OutcomePending
}

// setupProgressKey is absent on an install set up before Magpie stored the wizard state, so it reads inactive.
var setupProgressKey = settings.NewKey(owner.Identity, "setupProgress", SetupProgress{})

func startedSetup() SetupProgress {
	return SetupProgress{Active: true, Outcomes: map[SetupStep]StepOutcome{StepLocalAdmin: OutcomeDone}}
}

// SetupService keeps the first-run wizard state, so a reload resumes the wizard where the admin left it.
type SetupService struct {
	store   *settings.Store
	checker ConnectionChecker
	folders RootFolderChecker
}

func NewSetupService(store *settings.Store, checker ConnectionChecker, folders RootFolderChecker) *SetupService {
	return &SetupService{store: store, checker: checker, folders: folders}
}

func (s *SetupService) Progress(ctx context.Context) (SetupProgress, error) {
	return setupProgressKey.Get(ctx, s.store)
}

// SetStep records the outcome of one step. A required step cannot be skipped, and a step with a connection
// is done only when the stored connection passes a check now.
func (s *SetupService) SetStep(ctx context.Context, step SetupStep, outcome StepOutcome) (SetupProgress, error) {
	i := slices.IndexFunc(SetupSteps, func(spec SetupStepSpec) bool { return spec.Step == step })
	if i < 0 {
		return SetupProgress{}, fmt.Errorf("%w: %s", ErrUnknownStep, step)
	}
	spec := SetupSteps[i]
	if outcome != OutcomeDone && outcome != OutcomeSkipped {
		return SetupProgress{}, ErrInvalidOutcome
	}
	if outcome == OutcomeSkipped && spec.Required {
		return SetupProgress{}, ErrStepRequired
	}
	progress, err := s.Progress(ctx)
	if err != nil {
		return SetupProgress{}, err
	}
	if !progress.Active {
		return SetupProgress{}, ErrSetupNotActive
	}
	if outcome == OutcomeDone {
		if err := s.checkDone(ctx, spec); err != nil {
			return SetupProgress{}, err
		}
	}
	next := SetupProgress{Active: true, Outcomes: maps.Clone(progress.Outcomes)}
	if next.Outcomes == nil {
		next.Outcomes = map[SetupStep]StepOutcome{}
	}
	if outcome == OutcomeSkipped && next.Outcome(step) == OutcomeDone {
		return progress, nil
	}
	next.Outcomes[step] = outcome
	return next, setupProgressKey.Set(ctx, s.store, next)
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
	for _, spec := range SetupSteps {
		if spec.Required && progress.Outcome(spec.Step) != OutcomeDone {
			return SetupProgress{}, fmt.Errorf("%w: %s", ErrStepsOpen, spec.Step)
		}
	}
	progress.Active = false
	return progress, setupProgressKey.Set(ctx, s.store, progress)
}

// checkDone returns why the step cannot be done now, or nil.
func (s *SetupService) checkDone(ctx context.Context, spec SetupStepSpec) error {
	if spec.Connection != "" {
		check, err := s.checker.Check(ctx, spec.Connection)
		if err != nil {
			return err
		}
		if check.Status != health.StatusHealthy {
			return fmt.Errorf("%w: %s", ErrConnectionCheck, checkProblem(check))
		}
	}
	if spec.NeedsRootFolder {
		exists, err := s.folders.HasRootFolder(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNoRootFolder
		}
	}
	return nil
}

func checkProblem(check health.Check) string {
	if check.Status == health.StatusNotConfigured {
		return "the connection is not set up"
	}
	return check.Error
}
