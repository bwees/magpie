// Package site serves the web application and what it says about this build.
package site

import (
	"context"
	"os"
	"time"

	"magpie/internal/platform/buildinfo"
	"magpie/internal/platform/config"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type AboutResponse struct {
	// Version is the release, or "dev" for a local build.
	Version string `json:"version"`
	// BuildDate is absent when the build did not record it.
	BuildDate *time.Time `json:"buildDate,omitzero"`
}

type Controller struct{ webDir string }

func NewController(c config.Config) *Controller { return &Controller{webDir: c.WebDir} }

func (c *Controller) RegisterRoutes(r *web.Router) {
	r.Get("/platform/about", c.about, web.Route{Access: web.SignedIn(), ID: "getAbout", Summary: "The Magpie version and build date"})
	if c.webDir != "" {
		r.WebApp(os.DirFS(c.webDir))
	}
}

func (c *Controller) about(context.Context, gusset.None) (AboutResponse, error) {
	about := AboutResponse{Version: buildinfo.Version}
	if built, err := time.Parse(time.RFC3339, buildinfo.BuildDate); err == nil {
		about.BuildDate = &built
	}
	return about, nil
}
