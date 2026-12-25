package controllers

import (
	"context"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// ScanController serves the library scan in Settings → Library.
type ScanController struct {
	library *services.LibraryService
}

func NewScanController(s *services.LibraryService) *ScanController {
	return &ScanController{library: s}
}

func (c *ScanController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/library/scan", c.status, web.Route{Access: admin, ID: "getLibraryScan", Summary: "The last library scan and the folders scans have found (admin)"})
	r.Post("/library/scan", c.start, web.Route{Access: admin, Status: http.StatusAccepted, ID: "startLibraryScan", Summary: "Scan the root folders for folders Magpie doesn't know yet; nothing happens while one runs (admin)"})
	r.Put("/library/scan/options", c.setOptions, web.Route{Access: admin, ID: "setLibraryScanOptions", Summary: "Choose whether matched folders are renamed to the fixed naming (admin)"})
}

func (c *ScanController) status(ctx context.Context, _ gusset.None) (dtos.LibraryScanResponse, error) {
	return scanResponse(c.library.ScanStatus(ctx))
}

func (c *ScanController) start(ctx context.Context, _ gusset.None) (dtos.LibraryScanResponse, error) {
	return scanResponse(c.library.StartScan(ctx))
}

func (c *ScanController) setOptions(ctx context.Context, in dtos.ScanOptionsRequest) (dtos.LibraryScanResponse, error) {
	if err := c.library.SetScanOptions(ctx, services.ScanOptions(in)); err != nil {
		return dtos.LibraryScanResponse{}, err
	}
	return scanResponse(c.library.ScanStatus(ctx))
}

func scanResponse(s services.ScanStatus, err error) (dtos.LibraryScanResponse, error) {
	return dtos.LibraryScanResponse{
		Running: s.Running, StartedAt: s.StartedAt, FinishedAt: s.FinishedAt, Error: s.Error, Reported: s.Reported,
		Found: s.Found, Linked: s.Linked, Ignored: s.Ignored, RenameMatched: s.Options.RenameMatched,
	}, err
}
