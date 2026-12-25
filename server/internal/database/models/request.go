package models

import (
	"time"

	"magpie/internal/domain"
)

type IssueRow struct {
	ID            domain.IssueID `gorm:"primaryKey"`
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
	Comments int `gorm:"->"`
}

func (IssueRow) TableName() string { return "issues" }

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
	ID        domain.CommentID `gorm:"primaryKey"`
	IssueID   domain.IssueID
	UserID    domain.UserID
	Body      string
	CreatedAt time.Time
}

func (CommentRow) TableName() string { return "issue_comments" }

type RequestRow struct {
	ID            domain.RequestID `gorm:"primaryKey"`
	UserID        domain.UserID
	Kind          domain.MediaKind
	TmdbID        domain.TmdbID
	TitleID       *domain.TitleID
	Scope         string
	Seasons       []int `gorm:"serializer:json"`
	ProfileID     domain.ProfileID
	Status        domain.RequestStatus
	CreatedAt     time.Time
	DecidedBy     *domain.UserID
	DecidedAt     *time.Time
	DeclineReason *string
	FailureReason *string
	AvailableAt   *time.Time
	// TotalItems and AvailableItems are the item progress, read by withItemCounts and never written.
	TotalItems     int `gorm:"->"`
	AvailableItems int `gorm:"->"`
}

func (RequestRow) TableName() string { return "requests_requests" }

func (r RequestRow) ToAPI() domain.Request {
	return domain.Request{
		ID:             r.ID,
		User:           r.UserID,
		Kind:           r.Kind,
		Tmdb:           r.TmdbID,
		Title:          r.TitleID,
		Scope:          r.Scope,
		Seasons:        r.Seasons,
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

func (ItemRow) TableName() string { return "requests_request_items" }

// OwnerRow says that a user has a Title in their library.
type OwnerRow struct {
	TitleID domain.TitleID `gorm:"primaryKey"`
	UserID  domain.UserID  `gorm:"primaryKey"`
}

func (OwnerRow) TableName() string { return "requests_owners" }

// Stored stores a movie's missing seasons as an empty list.
func (r RequestRow) Stored() *RequestRow {
	if r.Seasons == nil {
		r.Seasons = []int{}
	}
	return &r
}
