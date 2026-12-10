// Package api is Activity's public contract: the timeline/pipeline/notification Reader, the events
// Activity publishes and the migration Importer. Spec: docs/spec/contexts/activity.md.
package api

import (
	"context"
	"slices"
	"time"

	"magpie/internal/domain"
)

// Stage is a main pipeline stage. Subtitles and transcode are separate chips beside the bar.
type Stage string

const (
	StageRequested   Stage = "REQUESTED"
	StageSearching   Stage = "SEARCHING"
	StageDownloading Stage = "DOWNLOADING"
	StageImporting   Stage = "IMPORTING"
	StageAvailable   Stage = "AVAILABLE"
)

// Stages lists the main stages from least to most advanced.
func Stages() []Stage {
	return []Stage{StageRequested, StageSearching, StageDownloading, StageImporting, StageAvailable}
}

// Severity values, from least to most severe.
const (
	SeverityInfo  = "INFO"
	SeverityWarn  = "WARN"
	SeverityError = "ERROR"
)

// SubsChip.State values.
const (
	SubsPending = "PENDING"
	SubsSettled = "SETTLED"
)

// TranscodeChip.State values.
const (
	TranscodeQueued  = "QUEUED"
	TranscodeRunning = "RUNNING"
	TranscodeDone    = "DONE"
	TranscodeSkipped = "SKIPPED"
	TranscodeFailed  = "FAILED"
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

// StepState is where one pipeline step of a movie or episode is.
type StepState string

const (
	// StepNone: the step has not run for the current file or grab.
	StepNone    StepState = "NONE"
	StepQueued  StepState = "QUEUED"
	StepRunning StepState = "RUNNING"
	StepDone    StepState = "DONE"
	StepFailed  StepState = "FAILED"
	// StepSkipped: the step did not run and will not, e.g. no download for a file a library scan found.
	StepSkipped StepState = "SKIPPED"
)

// Step is what one step did for a movie or episode. Readers fill the stored fields only; the live fields
// come from ephemeral progress events and are set by Activity's service.
type Step struct {
	State StepState
	// At is when the step reached State; nil when no event recorded it.
	At      *time.Time
	Reason  string // why it failed, was skipped, or waits
	Release string // the release the step worked on, when known
	Agent   *domain.AgentID
	Job     *domain.JobID

	// Phase names the running part of the step, e.g. ENCODING or CHECKING; "" when unknown.
	Phase string
	// Percent is 0–100 within Phase; nil when unknown.
	Percent *int
	// SpeedBps and Remaining are set for a running download.
	SpeedBps  *int64
	Remaining *time.Duration
}

// Steps are the four steps a movie or episode goes through, in order.
type Steps struct {
	Download, Import, Subtitles, Transcode Step
}

type PipelineRow struct {
	Title   domain.TitleID
	Episode *domain.EpisodeID // nil for movies
	// Season and Number are the episode's current numbering; 0 for movies.
	Season, Number int
	// Wanted is the projection's monitoring flag. Activity's service replaces it with Catalog's wanted scope.
	Wanted bool
	Stage  Stage
	Failed bool
	Detail string // human text, e.g. "Waiting for Jellyfin", "No accepted release"
	Steps  Steps
	// Percent is the live 0–100 progress of the running download, else of the running transcode; nil when
	// unknown. Activity's service sets it from ephemeral progress events.
	Percent *int
	// Download is set while DOWNLOADING; the UI overlays live % from ephemeral acquisition.DownloadProgressed.
	Download  *domain.DownloadID
	Subs      *SubsChip      // nil until a file exists
	Transcode *TranscodeChip // nil until the file is eligible (CutoffMet) or skipped
	Updated   time.Time
}

type SubsChip struct {
	State     string            // SubsPending | SubsSettled
	Satisfied []domain.Language // e.g. [en] → "Subs ✓ en"
	Missing   []domain.Language
}

type TranscodeChip struct {
	State  string        // TranscodeQueued | TranscodeRunning | TranscodeDone | TranscodeSkipped | TranscodeFailed
	Saved  *int          // percent saved, when DONE
	Reason string        // skip/failure reason
	Job    *domain.JobID // RUNNING: the UI overlays live % from ephemeral transcode.JobProgressed
}

type AttentionItem struct {
	ID, Kind, Ref, Text, Action string
	Title                       *domain.TitleID
	OpenedAt                    time.Time
	Cause                       string
	// Tier is set by Activity's service from the cause and the item's age.
	Tier string
	// Scope names the part of the title the item is about, e.g. "S01E03" or "3 episodes"; "" for all of it.
	Scope string
	// Subject names what an item without a title is about, e.g. an agent's host name.
	Subject string
	// Job is the failed job of a TRANSCODE_FAILED or GPU_JOB_FAILED item.
	Job *domain.JobID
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
	Severity string
	// Title is nil for history entries about no title (users, agents, services, requests not yet added).
	Title *domain.TitleID
	// TitleName is the title's name when the entry was recorded, so history keeps it after the title is removed.
	TitleName string
	// Topic groups history entries about no title, e.g. one agent or one service; TopicName names it.
	Topic, TopicName string
	Episodes         []domain.EpisodeID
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

// EffectiveLimit is the number of entries a Reader returns at most for p.
func (p Page) EffectiveLimit() int {
	if p.Limit <= 0 {
		return DefaultPageLimit
	}
	return min(p.Limit, MaxPageLimit)
}

// Reader is read-only and backed by Activity's repository. No other context depends on it in v1.
type Reader interface {
	// Timeline returns a title's entries, newest first. Unknown title → empty slice, no error.
	Timeline(ctx context.Context, title domain.TitleID, p Page) ([]TimelineEntry, error)
	// History returns the global feed (90-day retention), newest first. minSeverity keeps entries at
	// that severity or above (INFO < WARN < ERROR); "" keeps all.
	History(ctx context.Context, minSeverity string, p Page) ([]TimelineEntry, error)
	// Pipeline returns one row per movie or per episode of the title, episodes in season/number order.
	// A title with no events yet returns rows at REQUESTED once catalog.TitleAdded is processed; unknown → empty.
	Pipeline(ctx context.Context, title domain.TitleID) ([]PipelineRow, error)
	// TitleStages returns the summary stage per title: the least-advanced row (first in season/number
	// order on ties), for library grids. Unknown titles are absent from the map.
	TitleStages(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID]PipelineRow, error)
	// Notifications returns a user's in-app notifications, newest first.
	Notifications(ctx context.Context, user domain.UserID, unreadOnly bool, p Page) ([]Notification, error)
	// UnreadCount returns how many of the user's in-app notifications are unread.
	UnreadCount(ctx context.Context, user domain.UserID) (int, error)
	// Attention returns open attention items, oldest first. Admin view; requesters get none.
	Attention(ctx context.Context) ([]AttentionItem, error)
}
