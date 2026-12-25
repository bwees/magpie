package events

import (
	"magpie/internal/domain"
)

const (
	TypeNotificationCreated = "activity.NotificationCreated"
	TypeAttentionChanged    = "activity.AttentionChanged"
	TypeProjectionUpdated   = "activity.ProjectionUpdated"
)

// ProjectionUpdated.Projection values.
const (
	ProjectionTimeline = "TIMELINE"
	ProjectionHistory  = "HISTORY"
	ProjectionPipeline = "PIPELINE"
)

// Notification kinds: Notification.Kind and NotificationCreated.Kind values.
const (
	KindRequestPending      = "REQUEST_PENDING"
	KindRequestApproved     = "REQUEST_APPROVED"
	KindRequestDeclined     = "REQUEST_DECLINED"
	KindRequestAvailable    = "REQUEST_AVAILABLE"
	KindIssueReported       = "ISSUE_REPORTED"
	KindIssueReply          = "ISSUE_REPLY"
	KindIssueResolved       = "ISSUE_RESOLVED"
	KindImportFailed        = "IMPORT_FAILED"
	KindDownloadFailed      = "DOWNLOAD_FAILED"
	KindTranscodeFailed     = "TRANSCODE_FAILED"
	KindServiceUnreachable  = "SERVICE_UNREACHABLE"
	KindAgentOffline        = "AGENT_OFFLINE"
	KindGrabbed             = "GRABBED"
	KindImported            = "IMPORTED"
	KindTranscoded          = "TRANSCODED"
	KindBlockedFileRejected = "BLOCKED_FILE_REJECTED"
)

// NotificationCreated is one for each recipient of a notification, so that only this user gets it live.
type NotificationCreated struct {
	Notification string        `json:"notification"` // ID
	User         domain.UserID `json:"user"`
	Kind         string        `json:"kind"`
	Title        string        `json:"title"`
	Link         string        `json:"link"`
}

// AttentionChanged says that an attention item opened or cleared. Only admins get it live.
type AttentionChanged struct {
	Item  string `json:"item"` // attention item ID
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Open  bool   `json:"open"`  // false = cleared
	Count int    `json:"count"` // open items after this change (Home badge)
}

// ProjectionUpdated says that the timeline, the history or the pipeline changed, so that the views of it refetch.
type ProjectionUpdated struct {
	Projection string          `json:"projection"` // ProjectionTimeline | ProjectionHistory | ProjectionPipeline
	Title      *domain.TitleID `json:"title"`      // nil for history entries about no title
}

func (ProjectionUpdated) Type() string { return TypeProjectionUpdated }

func (ProjectionUpdated) Recorded() bool { return false }

func (NotificationCreated) Type() string { return TypeNotificationCreated }

func (NotificationCreated) Recorded() bool { return false }

// Recipient makes NotificationCreated personal: only User gets it live.
func (e NotificationCreated) Recipient() domain.UserID { return e.User }

func (AttentionChanged) Type() string { return TypeAttentionChanged }

func (AttentionChanged) Recorded() bool { return false }

// ActivityMessages lists every event that this package declares.
func ActivityMessages() []domain.Message {
	return []domain.Message{NotificationCreated{}, AttentionChanged{}, ProjectionUpdated{}}
}
