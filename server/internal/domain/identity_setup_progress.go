package domain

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

func (SetupStep) Values() []SetupStep {
	steps := make([]SetupStep, 0, len(SetupSteps))
	for _, spec := range SetupSteps {
		steps = append(steps, spec.Step)
	}
	return steps
}

// StepOutcome is what the admin did with a step.
type StepOutcome string

const (
	OutcomePending StepOutcome = "PENDING"
	OutcomeDone    StepOutcome = "DONE"
	OutcomeSkipped StepOutcome = "SKIPPED"
)

func (StepOutcome) Values() []StepOutcome {
	return []StepOutcome{OutcomePending, OutcomeDone, OutcomeSkipped}
}

// SetupStepSpec says whether a step is required, and what must be true for it to be done.
type SetupStepSpec struct {
	Step     SetupStep
	Required bool
	// Connection is the service whose stored config must pass a check before the step is done. Empty for none.
	Connection ExternalService
	// NeedsRootFolder means the step is done only when Library has a root folder.
	NeedsRootFolder bool
}

// SetupSteps lists every wizard step in order.
var SetupSteps = []SetupStepSpec{
	{Step: StepLocalAdmin, Required: true},
	{Step: StepTMDB, Required: true, Connection: ServiceTMDB},
	{Step: StepQBittorrent, Required: true, Connection: ServiceQBittorrent},
	{Step: StepProwlarr},
	{Step: StepJellyfin},
	{Step: StepLibraryFolders, Required: true, NeedsRootFolder: true},
	{Step: StepQualityPreset},
	{Step: StepWantedLanguages},
	{Step: StepOpenSubtitles},
	{Step: StepArrImport},
}
