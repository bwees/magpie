package domain

import (
	"slices"
	"time"
)

// PipelineStage is a main pipeline stage. Subtitles and transcode are separate steps.
type PipelineStage string

const (
	StageRequested   PipelineStage = "REQUESTED"
	StageSearching   PipelineStage = "SEARCHING"
	StageDownloading PipelineStage = "DOWNLOADING"
	StageImporting   PipelineStage = "IMPORTING"
	StageAvailable   PipelineStage = "AVAILABLE"
)

// Values lists the main stages from least to most advanced.
func (PipelineStage) Values() []PipelineStage {
	return []PipelineStage{StageRequested, StageSearching, StageDownloading, StageImporting, StageAvailable}
}

type Severity string

const (
	SeverityInfo  Severity = "INFO"
	SeverityWarn  Severity = "WARN"
	SeverityError Severity = "ERROR"
)

// Values lists the severities from least to most severe.
func (Severity) Values() []Severity { return []Severity{SeverityInfo, SeverityWarn, SeverityError} }

// SubsChip.State values.
const (
	SubsPending = "PENDING"
	SubsSettled = "SETTLED"
)

// AttentionItem.Kind and AttentionChanged.Kind values.
const (
	AttentionRequestPending  = "REQUEST_PENDING"
	AttentionIssueOpen       = "ISSUE_OPEN"
	AttentionPipelineFailed  = "PIPELINE_FAILED"
	AttentionAgentOffline    = "AGENT_OFFLINE"
	AttentionServiceDown     = "SERVICE_DOWN"
	AttentionTranscodeFailed = "TRANSCODE_FAILED"
	AttentionImportStopped   = "IMPORT_STOPPED"
	AttentionGPUJobFailed    = "GPU_JOB_FAILED"
)

// AttentionItem.Action values: the suggested action, which the UI turns into a button calling the item's owner.
const (
	ActionApprove        = "APPROVE"
	ActionRegrab         = "REGRAB"
	ActionRerunSubtitles = "RERUN_SUBTITLES"
	ActionOpenIssue      = "OPEN_ISSUE"
	ActionSearchAgain    = "SEARCH_AGAIN"
	ActionRetry          = "RETRY"
	ActionRetryImport    = "RETRY_IMPORT"
	ActionMapFiles       = "MAP_FILES"
	ActionViewAgent      = "VIEW_AGENT"
	ActionOpenTitle      = "OPEN_TITLE"
	ActionOpenSettings   = "OPEN_SETTINGS"
)

// AttentionItem.Tier values. NEEDS_YOU items alert; WATCHING items are problems Magpie still retries.
const (
	TierNeedsYou = "NEEDS_YOU"
	TierWatching = "WATCHING"
)

// AttentionItem.Cause values: why the item is open. The cause picks the action and the tier rule.
const (
	CauseRequest          = "REQUEST"
	CauseIssueVideo       = "ISSUE_VIDEO"
	CauseIssueAudio       = "ISSUE_AUDIO"
	CauseIssueSubtitle    = "ISSUE_SUBTITLE"
	CauseIssueOther       = "ISSUE_OTHER"
	CauseNoRelease        = "NO_ACCEPTED_RELEASE"
	CausePipelineFailed   = "PIPELINE_FAILED"
	CauseImportFailed     = "IMPORT_FAILED"
	CauseImportNeedsFiles = "IMPORT_NEEDS_MAPPING"
	CauseTranscodeFailed  = "TRANSCODE_FAILED"
	CauseGPUJobFailed     = "GPU_JOB_FAILED"
	CauseAgentOffline     = "AGENT_OFFLINE"
	CauseServiceDown      = "SERVICE_DOWN"
)

// PipelineStepState is where one pipeline step of a movie or episode is.
type PipelineStepState string

const (
	// StepNone: the step has not run for the current file or grab.
	StepNone    PipelineStepState = "NONE"
	StepQueued  PipelineStepState = "QUEUED"
	StepRunning PipelineStepState = "RUNNING"
	StepDone    PipelineStepState = "DONE"
	StepFailed  PipelineStepState = "FAILED"
	// StepSkipped: the step did not run and will not, e.g. no download for a file a library scan found.
	StepSkipped PipelineStepState = "SKIPPED"
)

func (PipelineStepState) Values() []PipelineStepState {
	return []PipelineStepState{StepNone, StepQueued, StepRunning, StepDone, StepFailed, StepSkipped}
}

// PipelineStep is what one step did for a movie or episode. Readers fill the stored fields only; the live fields
// come from progress events and are set by Activity's service.
type PipelineStep struct {
	State PipelineStepState
	// At is when the step reached State; nil when no event recorded it.
	At      *time.Time
	Reason  string // why it failed, was skipped, or waits
	Release string // the release the step worked on, when known
	Agent   *AgentID
	Job     *JobID

	// Phase names the running part of the step, e.g. ENCODING or CHECKING; "" when unknown.
	Phase string
	// Percent is 0–100 within Phase; nil when unknown.
	Percent *int
	// SpeedBps and Remaining are set for a running download.
	SpeedBps  *int64
	Remaining *time.Duration
}

// PipelineSteps are the four steps a movie or episode goes through, in order.
type PipelineSteps struct {
	Download, Import, Subtitles, Transcode PipelineStep
}

type PipelineRow struct {
	Title   TitleID
	Episode *EpisodeID // nil for movies
	// Season and Number are the episode's current numbering; 0 for movies.
	Season, Number int
	// Wanted is the projection's monitoring flag. Activity's service replaces it with Catalog's wanted scope.
	Wanted bool
	Stage  PipelineStage
	Failed bool
	Detail string // human text, e.g. "Waiting for Jellyfin", "No accepted release"
	Steps  PipelineSteps
	// Download is set while DOWNLOADING; the UI overlays live % from acquisition.DownloadProgressed.
	Download *DownloadID
	Subs     *SubsChip // nil until a file exists
	Updated  time.Time
}

type SubsChip struct {
	State     string     // SubsPending | SubsSettled
	Satisfied []Language // e.g. [en] → "Subs ✓ en"
	Missing   []Language
}

type AttentionItem struct {
	ID, Kind, Ref, Text, Action string
	Title                       *TitleID
	OpenedAt                    time.Time
	Cause                       string
	// Tier is set by Activity's service from the cause and the item's age.
	Tier string
	// Scope names the part of the title the item is about, e.g. "S01E03" or "3 episodes"; "" for all of it.
	Scope string
	// Subject names what an item without a title is about, e.g. an agent's host name.
	Subject string
	// Job is the failed job of a TRANSCODE_FAILED or GPU_JOB_FAILED item.
	Job *JobID
	// SnoozedUntil hides the item until that time.
	SnoozedUntil *time.Time
	// Muted is set when the user muted the item's title.
	Muted bool
	// ClearedAt is set on a resolved item.
	ClearedAt *time.Time
}

// decisionKinds are the attention kinds that ask for a decision. Nobody can dismiss or mute them: the
// request or issue stays open until someone decides.
var decisionKinds = []string{AttentionRequestPending, AttentionIssueOpen}

// Dismissible reports whether a user may dismiss the item.
func (a AttentionItem) Dismissible() bool {
	return !slices.Contains(decisionKinds, a.Kind)
}

// Mutable reports whether a user may mute the item's title.
func (a AttentionItem) Mutable() bool {
	return a.Dismissible() && a.Title != nil
}

type TimelineEntry struct {
	EventID  string
	Type     string
	Severity Severity
	// Title is nil for history entries about no title (users, agents, services, requests not yet added).
	Title *TitleID
	// TitleName is the title's name when the entry was recorded, so history keeps it after the title is removed.
	TitleName string
	// Topic groups history entries about no title, e.g. one agent or one service; TopicName names it.
	Topic, TopicName string
	Episodes         []EpisodeID
	Text             string
	Detail           string
	At               time.Time
}

type Notification struct {
	ID, Kind, Title, Body, Link string
	CreatedAt                   time.Time
	Read                        bool
	// ResolvedAt is set when the problem the notification reported cleared.
	ResolvedAt *time.Time
}

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

// Page selects entries strictly older than Before (nil = from the newest), at most Limit of them.
type Page struct {
	Before *time.Time
	Limit  int // ≤ 0 means DefaultPageLimit; capped at MaxPageLimit
}

// EffectiveLimit is the number of entries a query returns at most for p.
func (p Page) EffectiveLimit() int {
	if p.Limit <= 0 {
		return DefaultPageLimit
	}
	return min(p.Limit, MaxPageLimit)
}

const (
	MovieEpisode  = ""
	EmptyJSONList = "[]"
	// UnreadCondition selects unread notifications. A notice whose problem cleared is not unread.
	UnreadCondition = "read_at IS NULL AND resolved_at IS NULL"
)

type RefKind string
