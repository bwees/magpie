package domain

import (
	"github.com/bwees/gusset/apperr"
)

var (
	ErrSearchNotFound = apperr.New(apperr.KindNotFound, "search_not_found", "The search expired or never existed")

	ErrInvalidSearch   = apperr.New(apperr.KindInvalid, "invalid_search", "the search is not valid")
	ErrReleaseNotFound = apperr.New(apperr.KindNotFound, "release_not_found", "The release isn't in this search's results")
	ErrReleaseRejected = apperr.New(apperr.KindConflict, "release_rejected", "The release was rejected; use Override to grab it anyway")
	ErrAlreadyGrabbed  = apperr.New(apperr.KindConflict, "release_already_grabbed", "This release was already grabbed from this search")
)

// SearchRequest starts a search for a title, or for some of a series' episodes. It is also the job that does
// this in the background.
type SearchRequest struct {
	Title    TitleID       `json:"title"`
	Episodes []EpisodeID   `json:"episodes"`
	Trigger  SearchTrigger `json:"trigger"`
	// Removed are downloads the user removed for this search, which may not be dropped yet; the specs don't
	// count them as queued or recent.
	Removed []DownloadID `json:"removed,omitzero"`
}
