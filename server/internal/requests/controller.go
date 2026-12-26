package requests

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/requests/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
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
	TitleID   *domain.TitleID  `json:"titleId"`
	Scope     string           `json:"scope"`
	Seasons   []int            `json:"seasons"`
	ProfileID domain.ProfileID `json:"profileId"`
	Status    api.Status       `json:"status"`
	CreatedAt time.Time        `json:"createdAt"`
	DecidedBy *domain.UserID   `json:"decidedBy"`
	DecidedAt *time.Time       `json:"decidedAt"`
	// DeclineReason is set for DECLINED requests declined with a reason.
	DeclineReason string `json:"declineReason"`
	// FailureReason is a catalog.TitleAddFailed reason for FAILED requests.
	FailureReason  string `json:"failureReason"`
	AvailableItems int    `json:"availableItems"`
	TotalItems     int    `json:"totalItems"`
}

type StatusCountResponse struct {
	Status api.Status `json:"status"`
	Count  int        `json:"count"`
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
	Statuses []api.Status `query:"status" doc:"Only these statuses"`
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

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin, signedIn := web.Needs(domain.PermissionAdmin), web.SignedIn()
	r.Post("/requests", c.create, web.Route{Access: signedIn, ID: "createRequest", Summary: "Request a movie, a whole series or chosen seasons; admins and auto-approved users are approved at once"})
	r.Get("/requests", c.list, web.Route{Access: signedIn, ID: "listRequests", Summary: "Requests the viewer may see, newest first: their own unless they may view others'"})
	r.Get("/requests/titles/{titleId}/seasons", c.titleSeasons, web.Route{Access: signedIn, ID: "getTitleRequestSeasons", Summary: "Each season of a tracked series: whether Magpie monitors it and whether an open request covers it"})
	r.Get("/requests/titles/{titleId}/owners", c.titleOwners, web.Route{Access: admin, ID: "getTitleOwners", Summary: "The users who have the Title in their library (admin)"})
	r.Get("/requests/library", c.myLibrary, web.Route{Access: signedIn, ID: "getMyLibrary", Summary: "The Titles in the viewer's library"})
	r.Delete("/requests/library/{titleId}", c.removeFromLibrary, web.Route{Access: signedIn, ID: "removeFromMyLibrary", Summary: "Remove a Title from the viewer's library and delete their requests for it; the last owner's removal deletes the Title and its files"})
	r.Get("/requests/{id}", c.get, web.Route{Access: signedIn, ID: "getRequest", Summary: "One request with its item progress"})
	r.Post("/requests/{id}/approve", c.approve, web.Route{Access: admin, Status: http.StatusOK, ID: "approveRequest", Summary: "Approve a pending request, optionally with another profile (admin)"})
	r.Post("/requests/{id}/decline", c.decline, web.Route{Access: admin, Status: http.StatusOK, ID: "declineRequest", Summary: "Decline a pending request (admin)"})
	r.Post("/requests/{id}/retry", c.retry, web.Route{Access: admin, Status: http.StatusOK, ID: "retryRequest", Summary: "Approve a failed request again (admin)"})
	r.Delete("/requests/{id}", c.cancel, web.Route{Access: signedIn, ID: "cancelRequest", Summary: "Cancel your own pending request"})

	r.Post("/requests/issues", c.reportIssue, web.Route{Access: signedIn, ID: "reportIssue", Summary: "Report a problem with a Title or one episode (needs the report-issues toggle)"})
	r.Get("/requests/issues", c.listIssues, web.Route{Access: signedIn, ID: "listIssues", Summary: "Issues the viewer may see, newest first: their own unless they may view others' requests"})
	r.Get("/requests/issues/{id}", c.issueThread, web.Route{Access: signedIn, ID: "getIssue", Summary: "One issue with its comment thread"})
	r.Post("/requests/issues/{id}/comments", c.commentIssue, web.Route{Access: signedIn, ID: "commentIssue", Summary: "Reply on an issue (its reporter or an admin)"})
	r.Post("/requests/issues/{id}/actions", c.issueAction, web.Route{Access: admin, Status: http.StatusOK, ID: "requestIssueAction", Summary: "Fix an open issue: blocklist and re-grab, or re-run subtitles (admin)"})
	r.Post("/requests/issues/{id}/resolve", c.resolveIssue, web.Route{Access: signedIn, Status: http.StatusOK, ID: "resolveIssue", Summary: "Close an issue by hand (its reporter or an admin)"})
}

func (c *Controller) create(ctx context.Context, in CreateRequestRequest) (RequestResponse, error) {
	view, err := c.service.Create(ctx, in.User.User, NewRequest{Kind: in.Kind, Tmdb: in.TmdbID, Scope: in.Scope, Seasons: in.Seasons})
	return requestResponse(view), err
}

func (c *Controller) list(ctx context.Context, in ListRequestsRequest) (RequestListResponse, error) {
	result, err := c.service.List(ctx, in.User, ListQuery{
		Statuses: in.Statuses, User: optional(in.Requester), Title: optional(in.Title), CountOnly: in.CountOnly,
	})
	if err != nil {
		return RequestListResponse{}, err
	}
	statuses := api.Status("").Values()
	response := RequestListResponse{
		Items:  make([]RequestResponse, 0, len(result.Items)),
		Total:  result.Total,
		Counts: make([]StatusCountResponse, 0, len(statuses)),
	}
	for _, view := range result.Items {
		response.Items = append(response.Items, requestResponse(view))
	}
	for _, status := range statuses {
		response.Counts = append(response.Counts, StatusCountResponse{Status: status, Count: result.Counts[status]})
	}
	return response, nil
}

// optional is nil for a parameter that the client did not send.
func optional[T ~string](v T) *T {
	if v == "" {
		return nil
	}
	return &v
}

func (c *Controller) get(ctx context.Context, in RequestByID) (RequestResponse, error) {
	view, err := c.service.Get(ctx, in.User, in.ID)
	return requestResponse(view), err
}

func (c *Controller) approve(ctx context.Context, in ApproveRequestRequest) (RequestResponse, error) {
	view, err := c.service.Approve(ctx, in.User.User, in.ID, in.ProfileID)
	return requestResponse(view), err
}

func (c *Controller) decline(ctx context.Context, in DeclineRequestRequest) (RequestResponse, error) {
	view, err := c.service.Decline(ctx, in.User.User, in.ID, in.Reason)
	return requestResponse(view), err
}

func (c *Controller) retry(ctx context.Context, in RequestByID) (RequestResponse, error) {
	view, err := c.service.Retry(ctx, in.User.User, in.ID)
	return requestResponse(view), err
}

func (c *Controller) cancel(ctx context.Context, in RequestByID) (gusset.None, error) {
	return gusset.None{}, c.service.Cancel(ctx, in.User.User, in.ID)
}

func (c *Controller) titleSeasons(ctx context.Context, in RequestedTitle) (TitleSeasonsResponse, error) {
	states, err := c.service.SeasonStates(ctx, in.ID)
	seasons := make([]SeasonStateResponse, 0, len(states))
	for _, state := range states {
		seasons = append(seasons, SeasonStateResponse(state))
	}
	return TitleSeasonsResponse{Seasons: seasons}, err
}

func (c *Controller) titleOwners(ctx context.Context, in RequestedTitle) (TitleOwnersResponse, error) {
	owners, err := c.service.TitleOwners(ctx, in.ID)
	response := TitleOwnersResponse{Owners: make([]RequesterResponse, 0, len(owners))}
	for _, owner := range owners {
		response.Owners = append(response.Owners, RequesterResponse{ID: owner.ID, DisplayName: owner.Name})
	}
	return response, err
}

func (c *Controller) myLibrary(ctx context.Context, in Viewer) (MyLibraryResponse, error) {
	titles, err := c.service.MyLibrary(ctx, in.User.User)
	return MyLibraryResponse{TitleIDs: titles}, err
}

func (c *Controller) removeFromLibrary(ctx context.Context, in RequestedTitle) (gusset.None, error) {
	return gusset.None{}, c.service.RemoveFromLibrary(ctx, in.User.User, in.ID)
}

func requestResponse(v RequestView) RequestResponse {
	seasons := v.Seasons
	if seasons == nil {
		seasons = []int{}
	}
	return RequestResponse{
		ID:             v.ID,
		Requester:      RequesterResponse{ID: v.User, DisplayName: v.RequesterName},
		Kind:           v.Kind,
		TmdbID:         v.Tmdb,
		TitleID:        v.Title,
		Scope:          v.Scope,
		Seasons:        seasons,
		ProfileID:      v.Profile,
		Status:         v.Status,
		CreatedAt:      v.CreatedAt,
		DecidedBy:      v.DecidedBy,
		DecidedAt:      v.DecidedAt,
		DeclineReason:  v.DeclineReason,
		FailureReason:  v.FailureReason,
		AvailableItems: v.AvailableItems,
		TotalItems:     v.TotalItems,
	}
}
