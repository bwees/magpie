package controllers

import (
	"context"
	"net/http"
	"os"
	"time"

	"magpie/internal/buildinfo"
	"magpie/internal/config"
	"magpie/internal/dtos"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type SiteController struct{ webDir string }

func NewSiteController(c config.Config) *SiteController { return &SiteController{webDir: c.WebDir} }

func (c *SiteController) RegisterRoutes(r *web.Router) {
	r.Get("/platform/about", c.about, web.Route{Access: web.SignedIn(), ID: "getAbout", Summary: "The Magpie version and build date"})
	// The probes of version 0.13 use this path, and an image can start before its probes change. The next version removes it.
	r.Handle("GET /api/health", http.RedirectHandler("/readyz", http.StatusPermanentRedirect), web.Route{Access: web.Public()})
	if c.webDir != "" {
		r.WebApp(os.DirFS(c.webDir))
	}
}

func (c *SiteController) about(context.Context, gusset.None) (dtos.AboutResponse, error) {
	about := dtos.AboutResponse{Version: buildinfo.Version}
	if built, err := time.Parse(time.RFC3339, buildinfo.BuildDate); err == nil {
		about.BuildDate = &built
	}
	return about, nil
}
