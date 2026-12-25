package controllers

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset/web"
)

// CutoffController serves the cutoff state of a title's files for the title page.
type CutoffController struct {
	cutoff *services.CutoffService
	gate   *providers.FileGate
}

func NewCutoffController(s *services.CutoffService, g *providers.FileGate) *CutoffController {
	return &CutoffController{cutoff: s, gate: g}
}

func (c *CutoffController) RegisterRoutes(r *web.Router) {
	r.Get("/acquisition/cutoff", c.list, web.Route{
		Access: web.Needs(domain.PermissionManageFiles), ID: "listCutoffStatus",
		Summary: "Whether each of a title's files meets its profile's cutoff and may still be upgraded (file managers)",
	})
}

func (c *CutoffController) list(ctx context.Context, in dtos.ListCutoffRequest) ([]dtos.CutoffStatusResponse, error) {
	if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
		return nil, err
	}
	statuses, err := c.cutoff.CutoffStatuses(ctx, in.Title)
	out := make([]dtos.CutoffStatusResponse, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, dtos.CutoffStatusResponse{
			File: s.File, Quality: s.Quality, CFScore: s.CFScore, CutoffMet: s.CutoffMet, UpgradesAllowed: s.UpgradesAllowed,
		})
	}
	return out, err
}
