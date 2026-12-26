package dtos

import (
	"time"

	"magpie/internal/domain"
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
	State       domain.ScanReviewState  `json:"state"`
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
