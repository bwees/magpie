package domain

import (
	"time"

	"github.com/bwees/gusset/apperr"
)

type RequestStatus string

const (
	StatusPending            RequestStatus = "PENDING"
	StatusApproved           RequestStatus = "APPROVED"
	StatusProcessing         RequestStatus = "PROCESSING"
	StatusPartiallyAvailable RequestStatus = "PARTIALLY_AVAILABLE"
	StatusAvailable          RequestStatus = "AVAILABLE"
	StatusDeclined           RequestStatus = "DECLINED"
	StatusFailed             RequestStatus = "FAILED"
)

// Values lists every status in the order the UI counts them.
func (RequestStatus) Values() []RequestStatus {
	return []RequestStatus{StatusPending, StatusApproved, StatusProcessing, StatusPartiallyAvailable, StatusAvailable, StatusDeclined, StatusFailed}
}

// Request.Scope values.
const (
	ScopeMovie      = "MOVIE"
	ScopeAllSeasons = "ALL_SEASONS"
	ScopeSeasons    = "SEASONS"
)

// Issue.Kind values.
const (
	IssueKindVideo    = "VIDEO"
	IssueKindAudio    = "AUDIO"
	IssueKindSubtitle = "SUBTITLE"
	IssueKindOther    = "OTHER"
)

// Issue.Status values.
const (
	IssueStatusOpen          = "OPEN"
	IssueStatusActionPending = "ACTION_PENDING"
	IssueStatusResolved      = "RESOLVED"
)

type Request struct {
	ID    RequestID
	User  UserID
	Kind  MediaKind
	Tmdb  TmdbID
	Title *TitleID // set once Catalog has the Title
	Scope string   // ScopeMovie | ScopeAllSeasons | ScopeSeasons
	// Seasons is set for ScopeSeasons.
	Seasons                    []int
	Profile                    ProfileID
	Status                     RequestStatus
	CreatedAt                  time.Time
	AvailableItems, TotalItems int
}

type Issue struct {
	ID        IssueID
	User      UserID
	Title     TitleID
	Episode   *EpisodeID
	Kind      string // IssueKind*
	Text      string
	Status    string // IssueStatus*
	Comments  int
	CreatedAt time.Time
}

var (
	ErrInvalidRequest   = apperr.New(apperr.KindInvalid, "", "the request is not valid")
	ErrAlreadyRequested = apperr.New(apperr.KindConflict, "already_requested", "already requested")
	ErrAlreadyMonitored = apperr.New(apperr.KindConflict, "already_monitored", "already in the library and monitored")
	ErrRequestNotFound  = apperr.New(apperr.KindNotFound, "request_not_found", "no such request")
	ErrWrongStatus      = apperr.New(apperr.KindConflict, "request_status", "not allowed in this status")
	ErrNotYours         = apperr.Forbidden("you can only cancel your own requests")
	ErrHiddenUser       = apperr.Forbidden("you can only see your own requests")
	ErrUnknownProfile   = apperr.New(apperr.KindInvalid, "unknown_profile", "no such quality profile")
)
