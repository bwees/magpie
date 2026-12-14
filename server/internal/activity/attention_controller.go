package activity

import (
	"context"
	"errors"
	"net/http"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/platform/httpserver"
	"magpie/internal/platform/problem"

	"github.com/go-fuego/fuego"
)

const querySince = "since"

// AttentionItemResponse is one open or resolved attention item. Tier is NEEDS_YOU or WATCHING; Cause says
// why the item is open and Action is the one action that fixes it.
type AttentionItemResponse struct {
	ID       string    `json:"id" validate:"required"`
	Kind     string    `json:"kind" validate:"required"`
	Ref      string    `json:"ref" validate:"required"`
	TitleID  *string   `json:"titleId"`
	Text     string    `json:"text" validate:"required"`
	Action   string    `json:"action" validate:"required"`
	OpenedAt time.Time `json:"openedAt" validate:"required"`
	Tier     string    `json:"tier" validate:"required"`
	Cause    string    `json:"cause" validate:"required"`
	// Scope names the part of the title, e.g. "S01E03" or "3 episodes"; "" for the whole title.
	Scope string `json:"scope" validate:"required"`
	// Subject names an item without a title, e.g. an agent's host name or a service.
	Subject     string     `json:"subject" validate:"required"`
	JobID       *string    `json:"jobId"`
	Dismissible bool       `json:"dismissible" validate:"required"`
	Mutable     bool       `json:"mutable" validate:"required"`
	ResolvedAt  *time.Time `json:"resolvedAt"`
}

// SnoozeAttentionRequest snoozes an item for a DAY or a WEEK.
type SnoozeAttentionRequest struct {
	Length string `json:"length" validate:"required,oneof=DAY WEEK"`
}

func (c *Controller) registerAttention(server *fuego.Server) {
	tags := fuego.OptionTags(tagActivity)
	idPath := fuego.OptionPath(pathID, "Attention item ID")
	fuego.Get(server, "/activity/attention", c.attention, tags,
		fuego.OptionOperationID("getAttention"),
		fuego.OptionSummary("Open attention items, oldest first, without snoozed items or muted titles (admin)"),
	)
	fuego.Get(server, "/activity/attention/resolved", c.resolvedAttention, tags,
		fuego.OptionOperationID("getResolvedAttention"),
		fuego.OptionSummary("Attention items that cleared on their own since a time, newest first (admin)"),
		fuego.OptionQuery(querySince, "RFC 3339 time, e.g. the start of today", fuego.ParamRequired()),
	)
	fuego.Post(server, "/activity/attention/{id}/snooze", c.snoozeAttention, tags, idPath,
		fuego.OptionOperationID("snoozeAttention"),
		fuego.OptionSummary("Hide an attention item for a day or a week (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent),
	)
	fuego.Post(server, "/activity/attention/{id}/mute", c.muteAttention, tags, idPath,
		fuego.OptionOperationID("muteAttention"),
		fuego.OptionSummary("Hide the problems of the item's title until restored; not for requests and issues (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent),
	)
	fuego.Post(server, "/activity/attention/{id}/dismiss", c.dismissAttention, tags, idPath,
		fuego.OptionOperationID("dismissAttention"),
		fuego.OptionSummary("Dismiss one problem; requests and issues cannot be dismissed (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent),
	)
	fuego.Post(server, "/activity/attention/{id}/restore", c.restoreAttention, tags, idPath,
		fuego.OptionOperationID("restoreAttention"),
		fuego.OptionSummary("Undo a snooze, a dismissal or a mute (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent),
	)
}

func attentionProblem(err error) error {
	switch {
	case errors.Is(err, ErrAttentionNotFound):
		return problem.New(problem.TypeNotFound, http.StatusNotFound, "no such attention item")
	case errors.Is(err, ErrNotDismissible):
		return problem.New(problem.TypeConflict, http.StatusConflict, "requests and issues stay until someone decides")
	case errors.Is(err, ErrNotMutable):
		return problem.New(problem.TypeConflict, http.StatusConflict, "only a title's problems can be muted")
	case errors.Is(err, ErrBadSnooze):
		return badRequest("length must be DAY or WEEK")
	}
	return err
}

func (c *Controller) attention(ctx fuego.ContextNoBody) ([]AttentionItemResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	items, err := c.service.Attention(ctx.Context())
	if err != nil {
		return nil, err
	}
	return mapAll(items, attentionItemResponse), nil
}

func (c *Controller) resolvedAttention(ctx fuego.ContextNoBody) ([]AttentionItemResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	since, err := time.Parse(time.RFC3339Nano, ctx.QueryParam(querySince))
	if err != nil {
		return nil, badRequest("since must be an RFC 3339 time")
	}
	items, err := c.service.ResolvedAttention(ctx.Context(), since)
	if err != nil {
		return nil, err
	}
	return mapAll(items, attentionItemResponse), nil
}

func (c *Controller) snoozeAttention(ctx fuego.ContextWithBody[SnoozeAttentionRequest]) (any, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	body, err := ctx.Body()
	if err != nil {
		return nil, err
	}
	return nil, attentionProblem(c.service.SnoozeAttention(ctx.Context(), ctx.PathParam(pathID), body.Length))
}

func (c *Controller) muteAttention(ctx fuego.ContextNoBody) (any, error) {
	return c.itemChange(ctx, c.service.MuteAttention)
}

func (c *Controller) dismissAttention(ctx fuego.ContextNoBody) (any, error) {
	return c.itemChange(ctx, c.service.DismissAttention)
}

func (c *Controller) restoreAttention(ctx fuego.ContextNoBody) (any, error) {
	return c.itemChange(ctx, c.service.RestoreAttention)
}

func (c *Controller) itemChange(ctx fuego.ContextNoBody, change func(context.Context, string) error) (any, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	return nil, attentionProblem(change(ctx.Context(), ctx.PathParam(pathID)))
}

func attentionItemResponse(a api.AttentionItem) AttentionItemResponse {
	return AttentionItemResponse{
		ID: a.ID, Kind: a.Kind, Ref: a.Ref, TitleID: optional(a.Title), Text: a.Text, Action: a.Action, OpenedAt: a.OpenedAt,
		Tier: a.Tier, Cause: a.Cause, Scope: a.Scope, Subject: a.Subject, JobID: optional(a.Job),
		Dismissible: a.Dismissible(), Mutable: a.Mutable(), ResolvedAt: a.ClearedAt,
	}
}
