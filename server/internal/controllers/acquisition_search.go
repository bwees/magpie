package controllers

import (
	"context"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var errOverrideIsAdmin = apperr.Forbidden("only an admin can grab a rejected release")

type SearchController struct {
	searches  *services.SearchService
	downloads *services.DownloadService
	gate      *providers.FileGate
}

func NewSearchController(s *services.SearchService, d *services.DownloadService, g *providers.FileGate) *SearchController {
	return &SearchController{searches: s, downloads: d, gate: g}
}

func (c *SearchController) RegisterRoutes(r *web.Router) {
	manager := web.Needs(domain.PermissionManageFiles)
	r.Post("/acquisition/searches", c.start, web.Route{Access: manager, ID: "startSearch", Summary: "Start a search; results stream to the clients that watch it, and a non-interactive one grabs on its own (file managers)"})
	r.Get("/acquisition/searches/{id}", c.get, web.Route{Access: manager, ID: "getSearch", Summary: "A search's cached state, for reconnect and refresh (file managers)"})
	r.Delete("/acquisition/searches/{id}", c.cancel, web.Route{Access: manager, ID: "cancelSearch", Summary: "Cancel a search's in-flight indexer queries (file managers)"})
	r.Post("/acquisition/searches/{id}/grab", c.grab, web.Route{Access: manager, Status: http.StatusAccepted, ID: "grabRelease", Summary: "Grab a release from the search's cached results; override grabs a rejected one (file managers; override is admin)"})
}

func (c *SearchController) start(ctx context.Context, in dtos.StartSearchRequest) (dtos.SearchResponse, error) {
	if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
		return dtos.SearchResponse{}, err
	}
	trigger := domain.TriggerUserAuto
	if in.Interactive {
		trigger = domain.TriggerInteractive
	}
	snapshot, err := c.searches.Start(ctx, domain.SearchRequest{Title: in.Title, Episodes: in.Episodes, Trigger: trigger})
	return searchResponse(snapshot), err
}

func (c *SearchController) get(ctx context.Context, in dtos.SearchByID) (dtos.SearchResponse, error) {
	snapshot, err := c.managedSearch(ctx, in)
	return searchResponse(snapshot), err
}

func (c *SearchController) cancel(ctx context.Context, in dtos.SearchByID) (gusset.None, error) {
	if _, err := c.managedSearch(ctx, in); err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.searches.Cancel(in.ID)
}

func (c *SearchController) grab(ctx context.Context, in dtos.GrabRequest) (dtos.GrabResponse, error) {
	if in.Override && !in.User.Admin {
		return dtos.GrabResponse{}, errOverrideIsAdmin
	}
	if _, err := c.managedSearch(ctx, in.SearchByID); err != nil {
		return dtos.GrabResponse{}, err
	}
	result, err := c.downloads.Grab(ctx, in.ID, in.ReleaseID, in.Override)
	return dtos.GrabResponse(result), err
}

func (c *SearchController) managedSearch(ctx context.Context, in dtos.SearchByID) (providers.SearchSnapshot, error) {
	snapshot, err := c.searches.Search(in.ID)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}
	return snapshot, c.gate.Require(ctx, in.User, snapshot.Title)
}

func searchResponse(s providers.SearchSnapshot) dtos.SearchResponse {
	indexers := make([]dtos.SearchIndexerResponse, 0, len(s.Indexers))
	for _, run := range s.Indexers {
		indexers = append(indexers, dtos.SearchIndexerResponse{Name: run.Indexer.Name, Status: run.Status, Message: run.Message})
	}
	return dtos.SearchResponse{
		SearchID:  s.ID,
		Title:     s.Title,
		Trigger:   s.Trigger,
		StartedAt: s.StartedAt,
		Completed: s.Completed,
		Cancelled: s.Cancelled,
		Profile:   searchProfileResponse(s.Profile),
		Indexers:  indexers,
		Releases:  s.Releases,
	}
}

func searchProfileResponse(p domain.Profile) dtos.SearchProfileResponse {
	response := dtos.SearchProfileResponse{ID: p.ID, Name: p.Name}
	if p.Cutoff >= 0 && p.Cutoff < len(p.Items) {
		response.Cutoff = itemName(p.Items[p.Cutoff])
	}
	for i, item := range p.Items {
		if !item.Allowed {
			continue
		}
		ids := make([]int, 0, len(item.Qualities))
		for _, q := range item.Qualities {
			ids = append(ids, q.ID)
		}
		response.Buckets = append(response.Buckets, dtos.QualityBucketResponse{Name: itemName(item), QualityIDs: ids, MeetsCutoff: i <= p.Cutoff})
	}
	for _, score := range p.FormatScores {
		if score.Score < 0 {
			response.PenalizedFormats = append(response.PenalizedFormats, score.Name)
		}
	}
	return response
}

func itemName(item domain.ProfileItem) string {
	if item.Group != nil {
		return item.Group.Name
	}
	if len(item.Qualities) > 0 {
		return item.Qualities[0].Name
	}
	return ""
}
