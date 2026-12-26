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

type RequestController struct {
	service *services.RequestService
}

func NewRequestController(s *services.RequestService) *RequestController {
	return &RequestController{service: s}
}

func (c *RequestController) RegisterRoutes(r *web.Router) {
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

func (c *RequestController) create(ctx context.Context, in dtos.CreateRequestRequest) (dtos.RequestResponse, error) {
	view, err := c.service.Create(ctx, in.User.User, services.NewRequest{Kind: in.Kind, Tmdb: in.TmdbID, Scope: in.Scope, Seasons: in.Seasons})
	return requestResponse(view), err
}

func (c *RequestController) list(ctx context.Context, in dtos.ListRequestsRequest) (dtos.RequestListResponse, error) {
	result, err := c.service.List(ctx, in.User, services.RequestQuery{
		Statuses: in.Statuses, User: optional(in.Requester), Title: optional(in.Title), CountOnly: in.CountOnly,
	})
	if err != nil {
		return dtos.RequestListResponse{}, err
	}
	statuses := domain.RequestStatus("").Values()
	response := dtos.RequestListResponse{
		Items:  make([]dtos.RequestResponse, 0, len(result.Items)),
		Total:  result.Total,
		Counts: make([]dtos.StatusCountResponse, 0, len(statuses)),
	}
	for _, view := range result.Items {
		response.Items = append(response.Items, requestResponse(view))
	}
	for _, status := range statuses {
		response.Counts = append(response.Counts, dtos.StatusCountResponse{Status: status, Count: result.Counts[status]})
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

func (c *RequestController) get(ctx context.Context, in dtos.RequestByID) (dtos.RequestResponse, error) {
	view, err := c.service.Get(ctx, in.User, in.ID)
	return requestResponse(view), err
}

func (c *RequestController) approve(ctx context.Context, in dtos.ApproveRequestRequest) (dtos.RequestResponse, error) {
	view, err := c.service.Approve(ctx, in.User.User, in.ID, in.ProfileID)
	return requestResponse(view), err
}

func (c *RequestController) decline(ctx context.Context, in dtos.DeclineRequestRequest) (dtos.RequestResponse, error) {
	view, err := c.service.Decline(ctx, in.User.User, in.ID, in.Reason)
	return requestResponse(view), err
}

func (c *RequestController) retry(ctx context.Context, in dtos.RequestByID) (dtos.RequestResponse, error) {
	view, err := c.service.Retry(ctx, in.User.User, in.ID)
	return requestResponse(view), err
}

func (c *RequestController) cancel(ctx context.Context, in dtos.RequestByID) (gusset.None, error) {
	return gusset.None{}, c.service.Cancel(ctx, in.User.User, in.ID)
}

func (c *RequestController) titleSeasons(ctx context.Context, in dtos.RequestedTitle) (dtos.TitleSeasonsResponse, error) {
	states, err := c.service.SeasonStates(ctx, in.ID)
	seasons := make([]dtos.SeasonStateResponse, 0, len(states))
	for _, state := range states {
		seasons = append(seasons, dtos.SeasonStateResponse(state))
	}
	return dtos.TitleSeasonsResponse{Seasons: seasons}, err
}

func (c *RequestController) titleOwners(ctx context.Context, in dtos.RequestedTitle) (dtos.TitleOwnersResponse, error) {
	owners, err := c.service.TitleOwners(ctx, in.ID)
	response := dtos.TitleOwnersResponse{Owners: make([]dtos.RequesterResponse, 0, len(owners))}
	for _, owner := range owners {
		response.Owners = append(response.Owners, dtos.RequesterResponse{ID: owner.ID, DisplayName: owner.Name})
	}
	return response, err
}

func (c *RequestController) myLibrary(ctx context.Context, in dtos.Viewer) (dtos.MyLibraryResponse, error) {
	titles, err := c.service.MyLibrary(ctx, in.User.User)
	return dtos.MyLibraryResponse{TitleIDs: titles}, err
}

func (c *RequestController) removeFromLibrary(ctx context.Context, in dtos.RequestedTitle) (gusset.None, error) {
	return gusset.None{}, c.service.RemoveFromLibrary(ctx, in.User.User, in.ID)
}

func requestResponse(v services.RequestView) dtos.RequestResponse {
	seasons := v.Seasons
	if seasons == nil {
		seasons = []int{}
	}
	return dtos.RequestResponse{
		ID:             v.ID,
		Requester:      dtos.RequesterResponse{ID: v.User, DisplayName: v.RequesterName},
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
