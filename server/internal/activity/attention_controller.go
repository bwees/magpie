package activity

import (
	"context"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset"
)

// AttentionItemResponse is one open or resolved attention item. Tier is NEEDS_YOU or WATCHING; Cause says
// why the item is open and Action is the one action that fixes it.
type AttentionItemResponse struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Ref      string          `json:"ref"`
	TitleID  *domain.TitleID `json:"titleId"`
	Text     string          `json:"text"`
	Action   string          `json:"action"`
	OpenedAt time.Time       `json:"openedAt"`
	Tier     string          `json:"tier"`
	Cause    string          `json:"cause"`
	// Scope names the part of the title, e.g. "S01E03" or "3 episodes"; "" for the whole title.
	Scope string `json:"scope"`
	// Subject names an item without a title, e.g. an agent's host name or a service.
	Subject     string        `json:"subject"`
	JobID       *domain.JobID `json:"jobId"`
	Dismissible bool          `json:"dismissible"`
	Mutable     bool          `json:"mutable"`
	ResolvedAt  *time.Time    `json:"resolvedAt"`
}

type AttentionByID struct {
	ID string `path:"id"`
}

type SnoozeAttentionRequest struct {
	AttentionByID
	Length SnoozeLength `json:"length"`
}

type ResolvedAttentionRequest struct {
	Since time.Time `query:"since" required:"true" doc:"RFC 3339 time, e.g. the start of today"`
}

func (c *Controller) attention(ctx context.Context, _ gusset.None) ([]AttentionItemResponse, error) {
	items, err := c.service.Attention(ctx)
	return mapAll(items, attentionItemResponse), err
}

func (c *Controller) resolvedAttention(ctx context.Context, in ResolvedAttentionRequest) ([]AttentionItemResponse, error) {
	items, err := c.service.ResolvedAttention(ctx, in.Since)
	return mapAll(items, attentionItemResponse), err
}

func (c *Controller) snoozeAttention(ctx context.Context, in SnoozeAttentionRequest) (gusset.None, error) {
	return gusset.None{}, c.service.SnoozeAttention(ctx, in.ID, in.Length)
}

func (c *Controller) muteAttention(ctx context.Context, in AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.MuteAttention(ctx, in.ID)
}

func (c *Controller) dismissAttention(ctx context.Context, in AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.DismissAttention(ctx, in.ID)
}

func (c *Controller) restoreAttention(ctx context.Context, in AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.RestoreAttention(ctx, in.ID)
}

func attentionItemResponse(a api.AttentionItem) AttentionItemResponse {
	return AttentionItemResponse{
		ID: a.ID, Kind: a.Kind, Ref: a.Ref, TitleID: a.Title, Text: a.Text, Action: a.Action, OpenedAt: a.OpenedAt,
		Tier: a.Tier, Cause: a.Cause, Scope: a.Scope, Subject: a.Subject, JobID: a.Job,
		Dismissible: a.Dismissible(), Mutable: a.Mutable(), ResolvedAt: a.ClearedAt,
	}
}
