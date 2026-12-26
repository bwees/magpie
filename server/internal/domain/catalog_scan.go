package domain

import (
	"errors"
	"time"

	"github.com/bwees/gusset/apperr"
)

// ScanReviewState is where a library folder Catalog couldn't match with certainty stands.
type ScanReviewState string

const (
	ScanReviewPending ScanReviewState = "PENDING"
	ScanReviewMatched ScanReviewState = "MATCHED"
	ScanReviewIgnored ScanReviewState = "IGNORED"
)

func (ScanReviewState) Values() []ScanReviewState {
	return []ScanReviewState{ScanReviewPending, ScanReviewMatched, ScanReviewIgnored}
}

var (
	ErrScanReviewNotFound = apperr.New(apperr.KindNotFound, "scan_review_not_found", "no such folder in the review queue")
	ErrScanReviewResolved = apperr.New(apperr.KindConflict, "scan_review_resolved", "the folder was already matched or ignored")
	ErrMatchedTitleGone   = errors.New("catalog: the matched title was removed meanwhile")
)

// ScanCandidate is one TMDB result a folder might be.
type ScanCandidate struct {
	Tmdb       TmdbID    `json:"tmdbId"`
	Kind       MediaKind `json:"kind"`
	Name       string    `json:"name"`
	Year       int       `json:"year"`
	Overview   string    `json:"overview"`
	PosterPath string    `json:"posterPath"`
	Score      float64   `json:"score"`
	// PosterURL is filled in when the row is read.
	PosterURL string `json:"-"`
}

// ScanReview is a library folder and what it might be.
type ScanReview struct {
	ID          string
	Folder      string
	Kind        MediaKind
	ParsedTitle string
	ParsedYear  *int
	TmdbHint    *TmdbID
	Candidates  []ScanCandidate
	State       ScanReviewState
	Title       *TitleID
	CreatedAt   time.Time
}
