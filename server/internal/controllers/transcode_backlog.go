package controllers

import (
	"context"

	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
)

func (c *TranscodeController) backlog(ctx context.Context, _ gusset.None) (dtos.BacklogResponse, error) {
	summary, err := c.jobs.Backlog(ctx)
	return dtos.BacklogResponse(summary), err
}

func (c *TranscodeController) sweep(ctx context.Context, _ gusset.None) (dtos.BacklogResponse, error) {
	if err := c.jobs.RequestSweep(ctx); err != nil {
		return dtos.BacklogResponse{}, err
	}
	return c.backlog(ctx, gusset.None{})
}

func (c *TranscodeController) listExclusions(ctx context.Context, _ gusset.None) ([]dtos.ExclusionResponse, error) {
	exclusions, err := c.jobs.Exclusions(ctx)
	response := make([]dtos.ExclusionResponse, 0, len(exclusions))
	for _, e := range exclusions {
		response = append(response, dtos.ExclusionResponse(e))
	}
	return response, err
}

func (c *TranscodeController) exclude(ctx context.Context, in dtos.ExclusionRequest) (dtos.ExclusionResponse, error) {
	e := services.Exclusion(in)
	return dtos.ExclusionResponse(e.Row()), c.jobs.Exclude(ctx, e)
}

func (c *TranscodeController) include(ctx context.Context, in dtos.ExclusionRequest) (gusset.None, error) {
	return gusset.None{}, c.jobs.Include(ctx, services.Exclusion(in))
}
