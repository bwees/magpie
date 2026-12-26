package controllers

import (
	"context"
	"slices"

	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset/apperr"
)

func (c *RequestController) reportIssue(ctx context.Context, in dtos.ReportIssueRequest) (dtos.IssueResponse, error) {
	view, err := c.service.Report(ctx, in.User, services.NewIssue{Title: in.TitleID, Episode: in.EpisodeID, Kind: in.Kind, Text: in.Text})
	return issueResponse(view), err
}

func (c *RequestController) listIssues(ctx context.Context, in dtos.ListIssuesRequest) (dtos.IssueListResponse, error) {
	for _, status := range in.Statuses {
		if !slices.Contains(services.AllIssueStatuses, status) {
			return dtos.IssueListResponse{}, apperr.InvalidField("status", "unknown status %s", status)
		}
	}
	result, err := c.service.Issues(ctx, in.User, services.IssueQuery{
		Statuses: in.Statuses, User: optional(in.Reporter), Title: optional(in.Title), CountOnly: in.CountOnly,
	})
	response := dtos.IssueListResponse{Items: make([]dtos.IssueResponse, 0, len(result.Items)), Total: result.Total}
	for _, view := range result.Items {
		response.Items = append(response.Items, issueResponse(view))
	}
	return response, err
}

func (c *RequestController) issueThread(ctx context.Context, in dtos.IssueByID) (dtos.IssueThreadResponse, error) {
	view, comments, err := c.service.IssueThread(ctx, in.User, in.ID)
	response := dtos.IssueThreadResponse{Issue: issueResponse(view), Comments: make([]dtos.IssueCommentResponse, 0, len(comments))}
	for _, comment := range comments {
		response.Comments = append(response.Comments, commentResponse(comment))
	}
	return response, err
}

func (c *RequestController) commentIssue(ctx context.Context, in dtos.CommentIssueRequest) (dtos.IssueCommentResponse, error) {
	comment, err := c.service.Comment(ctx, in.User, in.ID, in.Body)
	return commentResponse(comment), err
}

func (c *RequestController) issueAction(ctx context.Context, in dtos.IssueActionRequest) (dtos.IssueResponse, error) {
	view, err := c.service.RequestAction(ctx, in.ID, in.Action, in.WaitingRemoved)
	return issueResponse(view), err
}

func (c *RequestController) resolveIssue(ctx context.Context, in dtos.IssueByID) (dtos.IssueResponse, error) {
	view, err := c.service.Resolve(ctx, in.User, in.ID)
	return issueResponse(view), err
}

func issueResponse(v services.IssueView) dtos.IssueResponse {
	response := dtos.IssueResponse{
		ID:         v.ID,
		Reporter:   dtos.RequesterResponse{ID: v.User, DisplayName: v.ReporterName},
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
		response.Episode = &dtos.IssueEpisodeResponse{ID: e.ID, Season: e.Season, Number: e.Number, Name: e.Name}
	}
	return response
}

func commentResponse(c services.CommentView) dtos.IssueCommentResponse {
	return dtos.IssueCommentResponse{ID: c.ID, Author: dtos.RequesterResponse{ID: c.Author, DisplayName: c.AuthorName}, Body: c.Body, CreatedAt: c.CreatedAt}
}
