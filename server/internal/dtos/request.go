package dtos

import (
	"time"

	"magpie/internal/domain"
)

type CreateRequestRequest struct {
	Kind   domain.MediaKind `json:"kind"`
	TmdbID domain.TmdbID    `json:"tmdbId"`
	// Scope is MOVIE for movies, ALL_SEASONS or SEASONS for series.
	Scope string `json:"scope"`
	// Seasons is set for SEASONS.
	Seasons []int `json:"seasons,omitzero"`
	User    domain.Principal
}

type RequestByID struct {
	ID   domain.RequestID `path:"id"`
	User domain.Principal
}

type ApproveRequestRequest struct {
	RequestByID
	// ProfileID overrides the default profile.
	ProfileID *domain.ProfileID `json:"profileId,omitzero"`
}

type DeclineRequestRequest struct {
	RequestByID
	Reason string `json:"reason,omitzero"`
}

type RequesterResponse struct {
	ID          domain.UserID `json:"id"`
	DisplayName string        `json:"displayName"`
}

type RequestResponse struct {
	ID        domain.RequestID  `json:"id"`
	Requester RequesterResponse `json:"requester"`
	Kind      domain.MediaKind  `json:"kind"`
	TmdbID    domain.TmdbID     `json:"tmdbId"`
	// TitleID is set once Catalog has the Title.
	TitleID   *domain.TitleID      `json:"titleId"`
	Scope     string               `json:"scope"`
	Seasons   []int                `json:"seasons"`
	ProfileID domain.ProfileID     `json:"profileId"`
	Status    domain.RequestStatus `json:"status"`
	CreatedAt time.Time            `json:"createdAt"`
	DecidedBy *domain.UserID       `json:"decidedBy"`
	DecidedAt *time.Time           `json:"decidedAt"`
	// DeclineReason is set for DECLINED requests declined with a reason.
	DeclineReason string `json:"declineReason"`
	// FailureReason is a catalog.TitleAddFailed reason for FAILED requests.
	FailureReason  string `json:"failureReason"`
	AvailableItems int    `json:"availableItems"`
	TotalItems     int    `json:"totalItems"`
}

type StatusCountResponse struct {
	Status domain.RequestStatus `json:"status"`
	Count  int                  `json:"count"`
}

type RequestListResponse struct {
	// Items is empty when count=true.
	Items []RequestResponse `json:"items"`
	// Total is how many requests match every filter.
	Total int `json:"total"`
	// Counts has every status, counted over the visible requests without the status filter.
	Counts []StatusCountResponse `json:"counts"`
}

// SeasonStateResponse is one season of a tracked series, for the season request picker.
type SeasonStateResponse struct {
	Number int `json:"number"`
	// Monitored is true when Magpie monitors every episode of the season.
	Monitored bool `json:"monitored"`
	// Requested is true when an open request of any user covers the season.
	Requested bool `json:"requested"`
}

type TitleSeasonsResponse struct {
	// Seasons are in number order. A movie has none.
	Seasons []SeasonStateResponse `json:"seasons"`
}

type TitleOwnersResponse struct {
	Owners []RequesterResponse `json:"owners"`
}

type MyLibraryResponse struct {
	TitleIDs []domain.TitleID `json:"titleIds"`
}

type ListRequestsRequest struct {
	Statuses []domain.RequestStatus `query:"status" doc:"Only these statuses"`
	// Requester narrows the list to one user.
	Requester domain.UserID  `query:"userId" doc:"Only this user's requests"`
	Title     domain.TitleID `query:"titleId" doc:"Only requests linked to this Title"`
	CountOnly bool           `query:"count" doc:"Return only the total and counts, without items"`
	User      domain.Principal
}

type RequestedTitle struct {
	ID   domain.TitleID `path:"titleId"`
	User domain.Principal
}

type Viewer struct{ User domain.Principal }
