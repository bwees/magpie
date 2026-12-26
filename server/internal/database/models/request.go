package models

import (
	"time"

	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

type IssueRow struct {
	ID            domain.IssueID
	UserID        domain.UserID
	TitleID       domain.TitleID
	EpisodeID     *domain.EpisodeID
	Kind          string
	Text          string
	Status        string
	PendingAction *string
	CreatedAt     time.Time
	ResolvedAt    *time.Time
	ResolvedBy    *string
	// Comments is the thread's length, read by withCommentCount and never written.
	Comments int `ant:"computed"`
}

func (IssueRow) Configure(b *ant.ModelBuilder[IssueRow]) {
	b.Table("issues")
	b.NoTimestamps()
	b.Index(&Issues.Status).And(&Issues.CreatedAt).Name("issues_status")
	b.Index(&Issues.TitleID).And(&Issues.Status).Name("issues_title")
	b.Index(&Issues.UserID).And(&Issues.CreatedAt).Name("issues_user")
	b.Check("issues_kind_check", "kind IN ('VIDEO', 'AUDIO', 'SUBTITLE', 'OTHER')")
	b.Check("issues_status_check", "status IN ('OPEN', 'ACTION_PENDING', 'RESOLVED')")
	b.Check("issues_pending_action_check", "pending_action IN ('REGRAB', 'RERUN_SUBTITLES')")
}

func (r IssueRow) ToAPI() domain.Issue {
	return domain.Issue{
		ID:        r.ID,
		User:      r.UserID,
		Title:     r.TitleID,
		Episode:   r.EpisodeID,
		Kind:      r.Kind,
		Text:      r.Text,
		Status:    r.Status,
		Comments:  r.Comments,
		CreatedAt: r.CreatedAt.UTC(),
	}
}

// Pending reports whether the issue waits for the given action to finish.
func (r IssueRow) Pending(action string) bool {
	return r.Status == domain.IssueStatusActionPending && r.PendingAction != nil && *r.PendingAction == action
}

type CommentRow struct {
	ID        domain.CommentID
	IssueID   domain.IssueID
	UserID    domain.UserID
	Body      string
	CreatedAt time.Time
}

func (CommentRow) Configure(b *ant.ModelBuilder[CommentRow]) {
	b.Table("issue_comments")
	b.NoTimestamps()
	b.Index(&IssueComments.IssueID).And(&IssueComments.CreatedAt).Name("issue_comments_issue")
	b.ForeignKey(ant.F(&IssueComments.IssueID)).References(ant.F(&Issues.ID)).OnDelete(ant.Cascade).NoIndex()
}

type RequestRow struct {
	ID            domain.RequestID
	UserID        domain.UserID
	Kind          domain.MediaKind
	TmdbID        domain.TmdbID
	TitleID       *domain.TitleID
	Scope         string
	Seasons       ant.JSON[[]int]
	ProfileID     domain.ProfileID
	Status        domain.RequestStatus
	CreatedAt     time.Time
	DecidedBy     *domain.UserID
	DecidedAt     *time.Time
	DeclineReason *string
	FailureReason *string
	AvailableAt   *time.Time
	// TotalItems and AvailableItems are the item progress, read by withItemCounts and never written.
	TotalItems     int `ant:"computed"`
	AvailableItems int `ant:"computed"`
}

func (RequestRow) Configure(b *ant.ModelBuilder[RequestRow]) {
	b.Table("requests_requests")
	b.NoTimestamps()
	b.Index(&Requests.Status).Name("requests_requests_status")
	b.Index(&Requests.TitleID).Name("requests_requests_title")
	b.Index(&Requests.Kind).And(&Requests.TmdbID).Name("requests_requests_tmdb")
	b.Index(&Requests.UserID).And(&Requests.CreatedAt).Name("requests_requests_user")
	b.Check("requests_requests_kind_check", "kind IN ('MOVIE', 'SERIES')")
	b.Check("requests_requests_scope_check", "scope IN ('MOVIE', 'ALL_SEASONS', 'SEASONS')")
	b.Check("requests_requests_seasons_check", "json_valid(seasons)")
	b.Check("requests_requests_status_check", "status IN ('PENDING', 'APPROVED', 'PROCESSING', 'PARTIALLY_AVAILABLE', 'AVAILABLE', 'DECLINED', 'FAILED')")
}

func (r RequestRow) ToAPI() domain.Request {
	return domain.Request{
		ID:             r.ID,
		User:           r.UserID,
		Kind:           r.Kind,
		Tmdb:           r.TmdbID,
		Title:          r.TitleID,
		Scope:          r.Scope,
		Seasons:        r.Seasons.V,
		Profile:        r.ProfileID,
		Status:         r.Status,
		CreatedAt:      r.CreatedAt.UTC(),
		AvailableItems: r.AvailableItems,
		TotalItems:     r.TotalItems,
	}
}

type ItemRow struct {
	RequestID   domain.RequestID
	EpisodeID   *domain.EpisodeID
	AvailableAt *time.Time
}

func (ItemRow) Configure(b *ant.ModelBuilder[ItemRow]) {
	b.Table("requests_request_items")
	b.NoKey()
	b.Index(&RequestItems.RequestID).AndExpr("COALESCE(episode_id, '')").Unique().Name("requests_request_items_key")
	b.ForeignKey(ant.F(&RequestItems.RequestID)).References(ant.F(&Requests.ID)).OnDelete(ant.Cascade).NoIndex()
}

// OwnerRow says that a user has a Title in their library.
type OwnerRow struct {
	TitleID domain.TitleID
	UserID  domain.UserID
}

func (OwnerRow) Configure(b *ant.ModelBuilder[OwnerRow]) {
	b.Table("requests_owners")
	b.CompositeKey(ant.F(&TitleOwners.TitleID), ant.F(&TitleOwners.UserID))
}

// Stored stores a movie's missing seasons as an empty list.
func (r RequestRow) Stored() *RequestRow {
	if r.Seasons.V == nil {
		r.Seasons.V = []int{}
	}
	return &r
}
