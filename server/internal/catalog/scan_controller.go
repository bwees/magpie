package catalog

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type ScanCandidateResponse struct {
	TmdbID    domain.TmdbID    `json:"tmdbId"`
	Kind      domain.MediaKind `json:"kind"`
	Name      string           `json:"name"`
	Year      int              `json:"year"`
	Overview  string           `json:"overview"`
	PosterURL *string          `json:"posterUrl"`
	// Score is 0–1: how alike the folder's title and year are to this result's.
	Score float64 `json:"score"`
}

// ScanReviewResponse is one library folder Catalog couldn't match with certainty.
type ScanReviewResponse struct {
	ID          string                  `json:"id"`
	FolderPath  string                  `json:"folderPath"`
	Kind        domain.MediaKind        `json:"kind"`
	ParsedTitle string                  `json:"parsedTitle"`
	ParsedYear  *int                    `json:"parsedYear"`
	TmdbHint    *domain.TmdbID          `json:"tmdbHint"`
	State       ScanReviewState         `json:"state"`
	TitleID     *domain.TitleID         `json:"titleId"`
	Candidates  []ScanCandidateResponse `json:"candidates"`
	CreatedAt   time.Time               `json:"createdAt"`
}

type ScanReviewByID struct {
	ID string `path:"id"`
}

type MatchScanReviewRequest struct {
	ScanReviewByID
	TmdbID domain.TmdbID `json:"tmdbId" minimum:"1"`
}

// ScanReviewController serves the library-scan review queue.
type ScanReviewController struct {
	service *Service
}

func NewScanReviewController(s *Service) *ScanReviewController {
	return &ScanReviewController{service: s}
}

func (c *ScanReviewController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/catalog/scan-review", c.list, web.Route{Access: admin, ID: "listScanReview", Summary: "Library folders a scan couldn't match with certainty, oldest first (admin)"})
	r.Post("/catalog/scan-review/{id}/match", c.match, web.Route{Access: admin, Status: http.StatusOK, Timeout: titleTimeout, ID: "matchScanReview", Summary: "Match a folder to a TMDB title; creates the title if it's new (admin)"})
	r.Post("/catalog/scan-review/{id}/ignore", c.ignore, web.Route{Access: admin, Status: http.StatusOK, ID: "ignoreScanReview", Summary: "Leave a folder out of the library; later scans don't ask again (admin)"})
}

func (c *ScanReviewController) list(ctx context.Context, _ gusset.None) ([]ScanReviewResponse, error) {
	reviews, err := c.service.ScanReviews(ctx)
	response := make([]ScanReviewResponse, 0, len(reviews))
	for _, r := range reviews {
		response = append(response, scanReviewResponse(r))
	}
	return response, err
}

func (c *ScanReviewController) match(ctx context.Context, in MatchScanReviewRequest) (ScanReviewResponse, error) {
	review, err := c.service.MatchScanReview(ctx, in.ID, in.TmdbID)
	return scanReviewResponse(review), err
}

func (c *ScanReviewController) ignore(ctx context.Context, in ScanReviewByID) (ScanReviewResponse, error) {
	review, err := c.service.IgnoreScanReview(ctx, in.ID)
	return scanReviewResponse(review), err
}

func scanReviewResponse(r ScanReview) ScanReviewResponse {
	candidates := make([]ScanCandidateResponse, 0, len(r.Candidates))
	for _, c := range r.Candidates {
		candidate := ScanCandidateResponse{TmdbID: c.Tmdb, Kind: c.Kind, Name: c.Name, Year: c.Year, Overview: c.Overview, Score: c.Score}
		if c.PosterURL != "" {
			candidate.PosterURL = &c.PosterURL
		}
		candidates = append(candidates, candidate)
	}
	return ScanReviewResponse{
		ID: r.ID, FolderPath: r.Folder, Kind: r.Kind, ParsedTitle: r.ParsedTitle, ParsedYear: r.ParsedYear,
		TmdbHint: r.TmdbHint, State: r.State, TitleID: r.Title, Candidates: candidates, CreatedAt: r.CreatedAt,
	}
}
