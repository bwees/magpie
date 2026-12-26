package library

import (
	"context"
	"magpie/internal/domain"
	"net/http"
	"time"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// LibraryScanResponse is the last library scan and the folders scans have found.
type LibraryScanResponse struct {
	Running    bool       `json:"running"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// Error says why the last scan stopped early; empty when it finished.
	Error string `json:"error"`
	// Reported is how many folders the last scan reported or relinked.
	Reported int `json:"reported"`
	// Found counts every folder scans have reported; Linked those whose files are in the library, Ignored
	// those matched but without a playable video.
	Found         int  `json:"found"`
	Linked        int  `json:"linked"`
	Ignored       int  `json:"ignored"`
	RenameMatched bool `json:"renameMatched"`
}

type ScanOptionsRequest struct {
	// RenameMatched moves a matched folder's videos and sidecars to the fixed naming.
	RenameMatched bool `json:"renameMatched"`
}

// ScanController serves the library scan in Settings → Library.
type ScanController struct {
	library *Service
}

func NewScanController(s *Service) *ScanController {
	return &ScanController{library: s}
}

func (c *ScanController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/library/scan", c.status, web.Route{Access: admin, ID: "getLibraryScan", Summary: "The last library scan and the folders scans have found (admin)"})
	r.Post("/library/scan", c.start, web.Route{Access: admin, Status: http.StatusAccepted, ID: "startLibraryScan", Summary: "Scan the root folders for folders Magpie doesn't know yet; nothing happens while one runs (admin)"})
	r.Put("/library/scan/options", c.setOptions, web.Route{Access: admin, ID: "setLibraryScanOptions", Summary: "Choose whether matched folders are renamed to the fixed naming (admin)"})
}

func (c *ScanController) status(ctx context.Context, _ gusset.None) (LibraryScanResponse, error) {
	return scanResponse(c.library.ScanStatus(ctx))
}

func (c *ScanController) start(ctx context.Context, _ gusset.None) (LibraryScanResponse, error) {
	return scanResponse(c.library.StartScan(ctx))
}

func (c *ScanController) setOptions(ctx context.Context, in ScanOptionsRequest) (LibraryScanResponse, error) {
	if err := c.library.SetScanOptions(ctx, ScanOptions(in)); err != nil {
		return LibraryScanResponse{}, err
	}
	return scanResponse(c.library.ScanStatus(ctx))
}

func scanResponse(s ScanStatus, err error) (LibraryScanResponse, error) {
	return LibraryScanResponse{
		Running: s.Running, StartedAt: s.StartedAt, FinishedAt: s.FinishedAt, Error: s.Error, Reported: s.Reported,
		Found: s.Found, Linked: s.Linked, Ignored: s.Ignored, RenameMatched: s.Options.RenameMatched,
	}, err
}
