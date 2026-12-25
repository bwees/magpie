package transcode

import (
	"context"

	"magpie/internal/transcode/api"

	"github.com/bwees/gusset"
)

type BacklogResponse struct {
	// Backlog is the queued jobs of files found by a library scan or a migration.
	Backlog int `json:"backlog"`
	// Eligible is every file that met its cutoff and isn't transcoded yet.
	Eligible int `json:"eligible"`
	// Skipped counts eligible files kept as they are, per reason; reasons without files are absent.
	Skipped map[api.SkipReason]int `json:"skipped"`
}

type ExclusionResponse struct {
	Scope ExclusionScope `json:"scope"`
	Ref   string         `json:"ref"` // a title ID or a root folder path
}

type ExclusionRequest struct {
	Scope ExclusionScope `path:"scope"`
	Ref   string         `path:"ref" doc:"Title ID, or the root folder path URL-encoded"`
}

func (c *Controller) backlog(ctx context.Context, _ gusset.None) (BacklogResponse, error) {
	summary, err := c.jobs.Backlog(ctx)
	return BacklogResponse(summary), err
}

func (c *Controller) sweep(ctx context.Context, _ gusset.None) (BacklogResponse, error) {
	if err := c.jobs.RequestSweep(ctx); err != nil {
		return BacklogResponse{}, err
	}
	return c.backlog(ctx, gusset.None{})
}

func (c *Controller) listExclusions(ctx context.Context, _ gusset.None) ([]ExclusionResponse, error) {
	exclusions, err := c.jobs.Exclusions(ctx)
	response := make([]ExclusionResponse, 0, len(exclusions))
	for _, e := range exclusions {
		response = append(response, ExclusionResponse(e))
	}
	return response, err
}

func (c *Controller) exclude(ctx context.Context, in ExclusionRequest) (ExclusionResponse, error) {
	e := Exclusion(in)
	return ExclusionResponse(e.row()), c.jobs.Exclude(ctx, e)
}

func (c *Controller) include(ctx context.Context, in ExclusionRequest) (gusset.None, error) {
	return gusset.None{}, c.jobs.Include(ctx, Exclusion(in))
}
