package dtos

import (
	"time"

	"magpie/internal/domain"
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
	Length domain.SnoozeLength `json:"length"`
}

type ResolvedAttentionRequest struct {
	Since time.Time `query:"since" required:"true" doc:"RFC 3339 time, e.g. the start of today"`
}
