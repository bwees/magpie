package controllers

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/dtos"

	"github.com/bwees/gusset"
)

func (c *ActivityController) attention(ctx context.Context, _ gusset.None) ([]dtos.AttentionItemResponse, error) {
	items, err := c.service.Attention(ctx)
	return mapAll(items, attentionItemResponse), err
}

func (c *ActivityController) resolvedAttention(ctx context.Context, in dtos.ResolvedAttentionRequest) ([]dtos.AttentionItemResponse, error) {
	items, err := c.service.ResolvedAttention(ctx, in.Since)
	return mapAll(items, attentionItemResponse), err
}

func (c *ActivityController) snoozeAttention(ctx context.Context, in dtos.SnoozeAttentionRequest) (gusset.None, error) {
	return gusset.None{}, c.service.SnoozeAttention(ctx, in.ID, in.Length)
}

func (c *ActivityController) muteAttention(ctx context.Context, in dtos.AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.MuteAttention(ctx, in.ID)
}

func (c *ActivityController) dismissAttention(ctx context.Context, in dtos.AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.DismissAttention(ctx, in.ID)
}

func (c *ActivityController) restoreAttention(ctx context.Context, in dtos.AttentionByID) (gusset.None, error) {
	return gusset.None{}, c.service.RestoreAttention(ctx, in.ID)
}

func attentionItemResponse(a domain.AttentionItem) dtos.AttentionItemResponse {
	return dtos.AttentionItemResponse{
		ID: a.ID, Kind: a.Kind, Ref: a.Ref, TitleID: a.Title, Text: a.Text, Action: a.Action, OpenedAt: a.OpenedAt,
		Tier: a.Tier, Cause: a.Cause, Scope: a.Scope, Subject: a.Subject, JobID: a.Job,
		Dismissible: a.Dismissible(), Mutable: a.Mutable(), ResolvedAt: a.ClearedAt,
	}
}
