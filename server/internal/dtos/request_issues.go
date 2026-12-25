package dtos

import (
	"time"

	"magpie/internal/domain"
)

type ReportIssueRequest struct {
	TitleID domain.TitleID `json:"titleId"`
	// EpisodeID narrows the issue to one episode of a series.
	EpisodeID *domain.EpisodeID `json:"episodeId,omitzero"`
	// Kind is VIDEO, AUDIO, SUBTITLE or OTHER.
	Kind string `json:"kind"`
	Text string `json:"text"`
	User domain.Principal
}

type IssueByID struct {
	ID   domain.IssueID `path:"id"`
	User domain.Principal
}

type ListIssuesRequest struct {
	Statuses  []string       `query:"status" doc:"Only these statuses"`
	Reporter  domain.UserID  `query:"userId" doc:"Only this reporter's issues"`
	Title     domain.TitleID `query:"titleId" doc:"Only issues on this Title"`
	CountOnly bool           `query:"count" doc:"Return only the total, without items"`
	User      domain.Principal
}

type CommentIssueRequest struct {
	IssueByID
	Body string `json:"body"`
}

type IssueActionRequest struct {
	IssueByID
	// Action is REGRAB or RERUN_SUBTITLES.
	Action string `json:"action"`
	// WaitingRemoved tells a REGRAB that the admin removed the download waiting for its files to be mapped
	// (Library's Remove & blocklist), which otherwise answers 409 import_waiting.
	WaitingRemoved bool `json:"waitingRemoved,omitzero"`
}

type IssueEpisodeResponse struct {
	ID     domain.EpisodeID `json:"id"`
	Season int              `json:"season"`
	Number int              `json:"number"`
	Name   string           `json:"name"`
}

type IssueResponse struct {
	ID       domain.IssueID    `json:"id"`
	Reporter RequesterResponse `json:"reporter"`
	TitleID  domain.TitleID    `json:"titleId"`
	// TitleName is "" when Catalog no longer has the Title.
	TitleName string `json:"titleName"`
	// EpisodeID is set for an issue on one episode; Episode has its numbering while Catalog knows it.
	EpisodeID *domain.EpisodeID     `json:"episodeId"`
	Episode   *IssueEpisodeResponse `json:"episode,omitzero"`
	Kind      string                `json:"kind"`
	Text      string                `json:"text"`
	// Status is OPEN, ACTION_PENDING or RESOLVED.
	Status string `json:"status"`
	// Action is the fix last asked for (REGRAB or RERUN_SUBTITLES), "" when none was.
	Action     string     `json:"action"`
	Comments   int        `json:"comments"`
	CreatedAt  time.Time  `json:"createdAt"`
	ResolvedAt *time.Time `json:"resolvedAt"`
	// ResolvedBy is ACTION, TITLE_REMOVED or the user ID who closed it; "" while open.
	ResolvedBy string `json:"resolvedBy"`
}

type IssueCommentResponse struct {
	ID        domain.CommentID  `json:"id"`
	Author    RequesterResponse `json:"author"`
	Body      string            `json:"body"`
	CreatedAt time.Time         `json:"createdAt"`
}

type IssueThreadResponse struct {
	Issue IssueResponse `json:"issue"`
	// Comments are oldest first.
	Comments []IssueCommentResponse `json:"comments"`
}

type IssueListResponse struct {
	// Items is empty when count=true.
	Items []IssueResponse `json:"items"`
	Total int             `json:"total"`
}
