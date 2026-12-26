package api

import "magpie/internal/domain"

const (
	TypeRequestCreated       = "requests.RequestCreated"
	TypeRequestApproved      = "requests.RequestApproved"
	TypeRequestDeclined      = "requests.RequestDeclined"
	TypeRequestCancelled     = "requests.RequestCancelled"
	TypeRequestLinked        = "requests.RequestLinked"
	TypeRequestAvailable     = "requests.RequestAvailable"
	TypeIssueReported        = "requests.IssueReported"
	TypeIssueCommented       = "requests.IssueCommented"
	TypeIssueActionRequested = "requests.IssueActionRequested"
	TypeIssueResolved        = "requests.IssueResolved"
	TypeLastOwnerRemoved     = "requests.LastOwnerRemoved"
)

// IssueActionRequested.Action values.
const (
	IssueActionRegrab         = "REGRAB"
	IssueActionRerunSubtitles = "RERUN_SUBTITLES"
)

// IssueResolved.By values besides a user ID.
const (
	// IssueResolvedByAction: a completed action closed the issue.
	IssueResolvedByAction = "ACTION"
	// IssueResolvedByTitleRemoved: the issue's Title left Catalog.
	IssueResolvedByTitleRemoved = "TITLE_REMOVED"
)

// RequestCreated: a request is waiting for approval. Not published for auto-approved requests.
type RequestCreated struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
	Kind    domain.MediaKind `json:"kind"`
	Tmdb    domain.TmdbID    `json:"tmdb"`
	Scope   string           `json:"scope"`
	Seasons []int            `json:"seasons"`
}

func (RequestCreated) Type() string   { return TypeRequestCreated }
func (RequestCreated) Recorded() bool { return true }

// RequestApproved: Catalog must make the scope tracked and monitored.
type RequestApproved struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
	Kind    domain.MediaKind `json:"kind"`
	Tmdb    domain.TmdbID    `json:"tmdb"`
	Scope   string           `json:"scope"`   // ScopeMovie | ScopeAllSeasons | ScopeSeasons
	Seasons []int            `json:"seasons"` // set for ScopeSeasons
	Profile domain.ProfileID `json:"profile"`
	// Auto is true when approved by the user's auto-approve toggle or admin role.
	Auto       bool          `json:"auto"`
	ApprovedBy domain.UserID `json:"approvedBy"`
}

func (RequestApproved) Type() string   { return TypeRequestApproved }
func (RequestApproved) Recorded() bool { return true }

// RequestDeclined goes to the history.
type RequestDeclined struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
	Reason  string           `json:"reason"`
}

func (RequestDeclined) Type() string   { return TypeRequestDeclined }
func (RequestDeclined) Recorded() bool { return true }

// RequestCancelled: the requester withdrew their pending request, and its row is gone.
type RequestCancelled struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
}

func (RequestCancelled) Type() string   { return TypeRequestCancelled }
func (RequestCancelled) Recorded() bool { return true }

// LastOwnerRemoved: the last owner removed the Title from their library. Catalog removes the
// Title, and Library deletes its files.
type LastOwnerRemoved struct {
	Title domain.TitleID `json:"title"`
	User  domain.UserID  `json:"user"`
}

func (LastOwnerRemoved) Type() string   { return TypeLastOwnerRemoved }
func (LastOwnerRemoved) Recorded() bool { return true }

// RequestLinked: the Title of an approved request is known, so its requester now sees the events of the Title.
type RequestLinked struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
	Title   domain.TitleID   `json:"title"`
}

func (RequestLinked) Type() string   { return TypeRequestLinked }
func (RequestLinked) Recorded() bool { return false }

// RequestAvailable: every item in scope is available. Published once per request.
type RequestAvailable struct {
	Request domain.RequestID `json:"request"`
	User    domain.UserID    `json:"user"`
	Title   domain.TitleID   `json:"title"`
}

func (RequestAvailable) Type() string   { return TypeRequestAvailable }
func (RequestAvailable) Recorded() bool { return true }

// IssueReported goes to the history.
type IssueReported struct {
	Issue   domain.IssueID    `json:"issue"`
	Title   domain.TitleID    `json:"title"`
	Episode *domain.EpisodeID `json:"episode"`
	Kind    string            `json:"kind"` // IssueKind*
	User    domain.UserID     `json:"user"`
}

func (IssueReported) Type() string   { return TypeIssueReported }
func (IssueReported) Recorded() bool { return true }

// IssueCommented: someone replied on an Issue.
type IssueCommented struct {
	Issue    domain.IssueID `json:"issue"`
	Author   domain.UserID  `json:"author"`
	Reporter domain.UserID  `json:"reporter"`
}

func (IssueCommented) Type() string   { return TypeIssueCommented }
func (IssueCommented) Recorded() bool { return true }

// IssueActionRequested: an admin chose a fix. It carries Title + Episode, not a MediaFile:
// Requests can't read Library. Acquisition and Subtitles resolve the file through library.Reader.
type IssueActionRequested struct {
	Issue   domain.IssueID    `json:"issue"`
	Title   domain.TitleID    `json:"title"`
	Episode *domain.EpisodeID `json:"episode"`
	Action  string            `json:"action"` // IssueActionRegrab | IssueActionRerunSubtitles
	// RemovedDownloads are downloads that waited for the user to map their import, which the admin removed
	// (Remove & blocklist) to make way for this REGRAB. Its search doesn't count them as queued, even before
	// Acquisition has dropped them. Empty otherwise.
	RemovedDownloads []domain.DownloadID `json:"removedDownloads"`
}

func (IssueActionRequested) Type() string   { return TypeIssueActionRequested }
func (IssueActionRequested) Recorded() bool { return true }

// IssueResolved: the Issue was closed, by a completed action or by a person.
type IssueResolved struct {
	Issue    domain.IssueID `json:"issue"`
	Reporter domain.UserID  `json:"reporter"`
	By       string         `json:"by"` // IssueResolvedByAction | IssueResolvedByTitleRemoved | user ID
}

func (IssueResolved) Type() string   { return TypeIssueResolved }
func (IssueResolved) Recorded() bool { return true }

// Messages lists every event and command this package declares, for the bus registry and the live schemas.
func Messages() []domain.Message {
	return []domain.Message{
		RequestCreated{},
		RequestApproved{},
		RequestDeclined{},
		RequestCancelled{},
		RequestLinked{},
		RequestAvailable{},
		IssueReported{},
		IssueCommented{},
		IssueActionRequested{},
		IssueResolved{},
		LastOwnerRemoved{},
	}
}
