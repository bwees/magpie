package acquisition

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/platform/access"

	"github.com/bwees/gusset/web"
)

type ListCutoffRequest struct {
	Title domain.TitleID `query:"title" required:"true" minLength:"1" doc:"Title ID"`
	User  domain.Principal
}

// CutoffStatusResponse says whether a library file is good enough yet.
type CutoffStatusResponse struct {
	File    domain.MediaFileID `json:"file"`
	Quality domain.Quality     `json:"quality"`
	CFScore int                `json:"cfScore"`
	// CutoffMet is quality at or above the profile's cutoff and CF score at or above its upgrade-until.
	CutoffMet bool `json:"cutoffMet"`
	// UpgradesAllowed is false once the file is transcoded or when its profile doesn't upgrade.
	UpgradesAllowed bool `json:"upgradesAllowed"`
}

// CutoffController serves the cutoff state of a title's files for the title page.
type CutoffController struct {
	cutoff *CutoffService
	gate   *access.FileGate
}

func NewCutoffController(s *CutoffService, g *access.FileGate) *CutoffController {
	return &CutoffController{cutoff: s, gate: g}
}

func (c *CutoffController) RegisterRoutes(r *web.Router) {
	r.Get("/acquisition/cutoff", c.list, web.Route{
		Access: web.Needs(domain.PermissionManageFiles), ID: "listCutoffStatus",
		Summary: "Whether each of a title's files meets its profile's cutoff and may still be upgraded (file managers)",
	})
}

func (c *CutoffController) list(ctx context.Context, in ListCutoffRequest) ([]CutoffStatusResponse, error) {
	if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
		return nil, err
	}
	statuses, err := c.cutoff.CutoffStatuses(ctx, in.Title)
	out := make([]CutoffStatusResponse, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, CutoffStatusResponse{
			File: s.File, Quality: s.Quality, CFScore: s.CFScore, CutoffMet: s.CutoffMet, UpgradesAllowed: s.UpgradesAllowed,
		})
	}
	return out, err
}
