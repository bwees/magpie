package controllers

import (
	"context"

	"magpie/internal/dtos"
	"magpie/internal/providers"

	"github.com/bwees/gusset/web"
)

type AccessController struct {
	gate *providers.FileGate
}

func NewAccessController(g *providers.FileGate) *AccessController {
	return &AccessController{gate: g}
}

func (c *AccessController) RegisterRoutes(r *web.Router) {
	r.Get("/access/titles/{id}", c.title, web.Route{Access: web.SignedIn(), ID: "getTitleAccess", Summary: "What the signed-in user may do with a title's media files"})
}

func (c *AccessController) title(ctx context.Context, in dtos.TitleByID) (dtos.TitleAccessResponse, error) {
	manage, err := c.gate.Allows(ctx, in.User, in.ID)
	return dtos.TitleAccessResponse{ManageFiles: manage}, err
}
