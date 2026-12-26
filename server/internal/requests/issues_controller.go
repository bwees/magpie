package requests

import (
	"context"
	"slices"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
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
	ID        CommentID         `json:"id"`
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

func (c *Controller) reportIssue(ctx context.Context, in ReportIssueRequest) (IssueResponse, error) {
	view, err := c.service.Report(ctx, in.User, NewIssue{Title: in.TitleID, Episode: in.EpisodeID, Kind: in.Kind, Text: in.Text})
	return issueResponse(view), err
}

func (c *Controller) listIssues(ctx context.Context, in ListIssuesRequest) (IssueListResponse, error) {
	for _, status := range in.Statuses {
		if !slices.Contains(AllIssueStatuses, status) {
			return IssueListResponse{}, apperr.InvalidField("status", "unknown status %s", status)
		}
	}
	result, err := c.service.Issues(ctx, in.User, IssueQuery{
		Statuses: in.Statuses, User: optional(in.Reporter), Title: optional(in.Title), CountOnly: in.CountOnly,
	})
	response := IssueListResponse{Items: make([]IssueResponse, 0, len(result.Items)), Total: result.Total}
	for _, view := range result.Items {
		response.Items = append(response.Items, issueResponse(view))
	}
	return response, err
}

func (c *Controller) issueThread(ctx context.Context, in IssueByID) (IssueThreadResponse, error) {
	view, comments, err := c.service.IssueThread(ctx, in.User, in.ID)
	response := IssueThreadResponse{Issue: issueResponse(view), Comments: make([]IssueCommentResponse, 0, len(comments))}
	for _, comment := range comments {
		response.Comments = append(response.Comments, commentResponse(comment))
	}
	return response, err
}

func (c *Controller) commentIssue(ctx context.Context, in CommentIssueRequest) (IssueCommentResponse, error) {
	comment, err := c.service.Comment(ctx, in.User, in.ID, in.Body)
	return commentResponse(comment), err
}

func (c *Controller) issueAction(ctx context.Context, in IssueActionRequest) (IssueResponse, error) {
	view, err := c.service.RequestAction(ctx, in.ID, in.Action, in.WaitingRemoved)
	return issueResponse(view), err
}

func (c *Controller) resolveIssue(ctx context.Context, in IssueByID) (IssueResponse, error) {
	view, err := c.service.Resolve(ctx, in.User, in.ID)
	return issueResponse(view), err
}

func issueResponse(v IssueView) IssueResponse {
	response := IssueResponse{
		ID:         v.ID,
		Reporter:   RequesterResponse{ID: v.User, DisplayName: v.ReporterName},
		TitleID:    v.Title,
		TitleName:  v.TitleName,
		EpisodeID:  v.Episode,
		Kind:       v.Kind,
		Text:       v.Text,
		Status:     v.Status,
		Action:     v.PendingAction,
		Comments:   v.Comments,
		CreatedAt:  v.CreatedAt,
		ResolvedAt: v.ResolvedAt,
		ResolvedBy: v.ResolvedBy,
	}
	if e := v.EpisodeInfo; e != nil {
		response.Episode = &IssueEpisodeResponse{ID: e.ID, Season: e.Season, Number: e.Number, Name: e.Name}
	}
	return response
}

func commentResponse(c CommentView) IssueCommentResponse {
	return IssueCommentResponse{ID: c.ID, Author: RequesterResponse{ID: c.Author, DisplayName: c.AuthorName}, Body: c.Body, CreatedAt: c.CreatedAt}
}
