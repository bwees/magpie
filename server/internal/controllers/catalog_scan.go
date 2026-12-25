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

// ScanReviewController serves the library-scan review queue.
type ScanReviewController struct {
	service *services.CatalogService
}

func NewScanReviewController(s *services.CatalogService) *ScanReviewController {
	return &ScanReviewController{service: s}
}

func (c *ScanReviewController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/catalog/scan-review", c.list, web.Route{Access: admin, ID: "listScanReview", Summary: "Library folders a scan couldn't match with certainty, oldest first (admin)"})
	r.Post("/catalog/scan-review/{id}/match", c.match, web.Route{Access: admin, Status: http.StatusOK, Timeout: services.TitleTimeout, ID: "matchScanReview", Summary: "Match a folder to a TMDB title; creates the title if it's new (admin)"})
	r.Post("/catalog/scan-review/{id}/ignore", c.ignore, web.Route{Access: admin, Status: http.StatusOK, ID: "ignoreScanReview", Summary: "Leave a folder out of the library; later scans don't ask again (admin)"})
}

func (c *ScanReviewController) list(ctx context.Context, _ gusset.None) ([]dtos.ScanReviewResponse, error) {
	reviews, err := c.service.ScanReviews(ctx)
	response := make([]dtos.ScanReviewResponse, 0, len(reviews))
	for _, r := range reviews {
		response = append(response, scanReviewResponse(r))
	}
	return response, err
}

func (c *ScanReviewController) match(ctx context.Context, in dtos.MatchScanReviewRequest) (dtos.ScanReviewResponse, error) {
	review, err := c.service.MatchScanReview(ctx, in.ID, in.TmdbID)
	return scanReviewResponse(review), err
}

func (c *ScanReviewController) ignore(ctx context.Context, in dtos.ScanReviewByID) (dtos.ScanReviewResponse, error) {
	review, err := c.service.IgnoreScanReview(ctx, in.ID)
	return scanReviewResponse(review), err
}

func scanReviewResponse(r domain.ScanReview) dtos.ScanReviewResponse {
	candidates := make([]dtos.ScanCandidateResponse, 0, len(r.Candidates))
	for _, c := range r.Candidates {
		candidate := dtos.ScanCandidateResponse{TmdbID: c.Tmdb, Kind: c.Kind, Name: c.Name, Year: c.Year, Overview: c.Overview, Score: c.Score}
		if c.PosterURL != "" {
			candidate.PosterURL = &c.PosterURL
		}
		candidates = append(candidates, candidate)
	}
	return dtos.ScanReviewResponse{
		ID: r.ID, FolderPath: r.Folder, Kind: r.Kind, ParsedTitle: r.ParsedTitle, ParsedYear: r.ParsedYear,
		TmdbHint: r.TmdbHint, State: r.State, TitleID: r.Title, Candidates: candidates, CreatedAt: r.CreatedAt,
	}
}
