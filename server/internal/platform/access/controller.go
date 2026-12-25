package access

import (
	"context"

	"magpie/internal/domain"

	"github.com/bwees/gusset/web"
)

type TitleAccessResponse struct {
	ManageFiles bool `json:"manageFiles"`
}

type TitleByID struct {
	ID   domain.TitleID `path:"id"`
	User domain.Principal
}

type Controller struct {
	gate *FileGate
}

func NewController(g *FileGate) *Controller {
	return &Controller{gate: g}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	r.Get("/access/titles/{id}", c.title, web.Route{Access: web.SignedIn(), ID: "getTitleAccess", Summary: "What the signed-in user may do with a title's media files"})
}

func (c *Controller) title(ctx context.Context, in TitleByID) (TitleAccessResponse, error) {
	manage, err := c.gate.Allows(ctx, in.User, in.ID)
	return TitleAccessResponse{ManageFiles: manage}, err
}
