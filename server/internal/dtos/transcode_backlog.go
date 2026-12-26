package dtos

import (
	"magpie/internal/domain"
)

type BacklogResponse struct {
	// Backlog is the queued jobs of files found by a library scan or a migration.
	Backlog int `json:"backlog"`
	// Eligible is every file that met its cutoff and isn't transcoded yet.
	Eligible int `json:"eligible"`
	// Skipped counts eligible files kept as they are, per reason; reasons without files are absent.
	Skipped map[domain.SkipReason]int `json:"skipped"`
}

type ExclusionResponse struct {
	Scope domain.ExclusionScope `json:"scope"`
	Ref   string                `json:"ref"` // a title ID or a root folder path
}

type ExclusionRequest struct {
	Scope domain.ExclusionScope `path:"scope"`
	Ref   string                `path:"ref" doc:"Title ID, or the root folder path URL-encoded"`
}
