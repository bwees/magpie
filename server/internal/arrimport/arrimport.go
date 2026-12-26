package arrimport

// CommitStep is one call group of the commit, in the order they run.
type CommitStep string

const (
	StepFormats   CommitStep = "CUSTOM_FORMATS"
	StepProfiles  CommitStep = "QUALITY_PROFILES"
	StepDelays    CommitStep = "DELAY_PROFILES"
	StepTitles    CommitStep = "TITLES"
	StepRoots     CommitStep = "ROOT_FOLDERS"
	StepFiles     CommitStep = "MEDIA_FILES"
	StepBlocklist CommitStep = "BLOCKLIST"
	StepHistory   CommitStep = "HISTORY"
)

var CommitSteps = []CommitStep{StepFormats, StepProfiles, StepDelays, StepTitles, StepRoots, StepFiles, StepBlocklist, StepHistory}

func (CommitStep) Values() []CommitStep { return CommitSteps }

// Options are the user's choices for the commit.
type Options struct {
	RenameFolders bool `json:"renameFolders"`
	ImportAliases bool `json:"importAliases"`
}

// Summary is what a commit imported and what it left for the user.
type Summary struct {
	Imported      map[CommitStep]int `json:"imported"`
	SkippedTitles []string           `json:"skippedTitles"`
	MissingFiles  []string           `json:"missingFiles"`
	UnmappedFiles []string           `json:"unmappedFiles"`
}

// Phase is where the migration is.
type Phase string

const (
	PhaseSetup        Phase = "SETUP"
	PhaseDryRunning   Phase = "DRY_RUN_RUNNING"
	PhaseDryRunFailed Phase = "DRY_RUN_FAILED"
	PhaseReview       Phase = "REVIEW"
	PhaseCommitting   Phase = "COMMIT_RUNNING"
	PhaseCommitFailed Phase = "COMMIT_FAILED"
	PhaseDone         Phase = "DONE"
)

func (Phase) Values() []Phase {
	return []Phase{PhaseSetup, PhaseDryRunning, PhaseDryRunFailed, PhaseReview, PhaseCommitting, PhaseCommitFailed, PhaseDone}
}

// Source is one app the user connected, or skipped.
type Source struct {
	App        App        `json:"app"`
	Connection Connection `json:"connection"`
	Version    string     `json:"version"`
	Skipped    bool       `json:"skipped"`
	// RootFolders are the app's root folders as it sees them, for the path step.
	RootFolders []string `json:"rootFolders"`
}

// Progress is the running job's position.
type Progress struct {
	Step  string `json:"step"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Session is the whole migration, stored as one document.
type Session struct {
	Sources          []Source      `json:"sources"`
	Paths            []PathRewrite `json:"paths"`
	CutoverConfirmed bool          `json:"cutoverConfirmed"`
	Options          Options       `json:"options"`
	Phase            Phase         `json:"phase"`
	RunID            string        `json:"runId"`
	Progress         Progress      `json:"progress"`
	Error            string        `json:"error"`
	FailedStep       CommitStep    `json:"failedStep"`
	Plan             *Plan         `json:"plan,omitempty"`
	Summary          *Summary      `json:"summary,omitempty"`
}

func NewSession() Session {
	return Session{Sources: []Source{}, Paths: []PathRewrite{}, Phase: PhaseSetup}
}

func (s Session) Running() bool {
	return s.Phase == PhaseDryRunning || s.Phase == PhaseCommitting
}

// CanCommit reports whether Commit may start: the plan is built, every review queue is settled and the
// cutover checklist is confirmed.
func (s Session) CanCommit() bool {
	planned := s.Phase == PhaseReview || s.Phase == PhaseCommitFailed
	return planned && s.Plan != nil && s.Plan.Reviews.Cleared() && s.CutoverConfirmed
}
