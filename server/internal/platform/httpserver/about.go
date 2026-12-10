package httpserver

import (
	"time"

	"github.com/go-fuego/fuego"

	"magpie/internal/platform/buildinfo"
)

const aboutRoute = "/platform/about"

type AboutResponse struct {
	// Version is the release, or "dev" for a local build.
	Version string `json:"version" validate:"required"`
	// BuildDate is absent when the build did not record it.
	BuildDate *time.Time `json:"buildDate,omitempty"`
}

type AboutController struct{}

func NewAboutController() *AboutController {
	return &AboutController{}
}

func (c *AboutController) Register(api *fuego.Server) {
	fuego.Get(api, aboutRoute, func(fuego.ContextNoBody) (AboutResponse, error) {
		return aboutResponse(), nil
	},
		fuego.OptionOperationID("getAbout"),
		fuego.OptionSummary("The Magpie version and build date"),
		fuego.OptionTags("platform"),
	)
}

func aboutResponse() AboutResponse {
	about := AboutResponse{Version: buildinfo.Version}
	if built, err := time.Parse(time.RFC3339, buildinfo.BuildDate); err == nil {
		about.BuildDate = &built
	}
	return about
}
