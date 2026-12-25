package acquisition

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/acquisition/api"
	"magpie/internal/domain"
	"magpie/internal/platform/access"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var errOverrideIsAdmin = apperr.Forbidden("only an admin can grab a rejected release")

// StartSearchRequest searches a title, or some of a series' episodes. A non-interactive search is the title
// page's Search button: it grabs on its own and ignores the delay.
type StartSearchRequest struct {
	Title       domain.TitleID     `json:"title"`
	Episodes    []domain.EpisodeID `json:"episodes,omitzero"`
	Interactive bool               `json:"interactive"`
	User        domain.Principal
}

type SearchByID struct {
	ID   domain.SearchID `path:"id"`
	User domain.Principal
}

// QualityBucketResponse is one allowed profile item, in profile order.
type QualityBucketResponse struct {
	Name       string `json:"name"`
	QualityIDs []int  `json:"qualityIds"`
	// MeetsCutoff is set on the cutoff item and every item ranked above it.
	MeetsCutoff bool `json:"meetsCutoff"`
}

type SearchProfileResponse struct {
	ID      domain.ProfileID        `json:"id"`
	Name    string                  `json:"name"`
	Cutoff  string                  `json:"cutoff"`
	Buckets []QualityBucketResponse `json:"buckets"`
	// PenalizedFormats are the custom formats the profile scores below zero, such as LQ.
	PenalizedFormats []string `json:"penalizedFormats"`
}

type SearchIndexerResponse struct {
	Name string `json:"name"`
	// Status is PENDING until the indexer answers, then DONE, FAILED or SKIPPED.
	Status  api.IndexerRunStatus `json:"status"`
	Message string               `json:"message"`
}

type SearchResponse struct {
	SearchID  domain.SearchID         `json:"searchId"`
	Title     domain.TitleID          `json:"title"`
	Trigger   api.SearchTrigger       `json:"trigger"`
	StartedAt time.Time               `json:"startedAt"`
	Completed bool                    `json:"completed"`
	Cancelled bool                    `json:"cancelled"`
	Profile   SearchProfileResponse   `json:"profile"`
	Indexers  []SearchIndexerResponse `json:"indexers"`
	// Releases are in arrival order; Rank is current.
	Releases []api.ReleaseDecision `json:"releases"`
}

type GrabRequest struct {
	SearchByID
	ReleaseID domain.ReleaseID `json:"releaseId"`
	// Override grabs a rejected release, skipping the decision engine.
	Override bool `json:"override"`
}

// GrabResponse says where the grab stands. CHECKING: a magnet waits for its file list before any content
// downloads. REJECTED: the release held a Blocked file and Next, if set, is the release grabbed instead.
type GrabResponse struct {
	Status      GrabStatus         `json:"status"`
	Download    *domain.DownloadID `json:"download,omitzero"`
	BlockedFile *string            `json:"blockedFile,omitzero"`
	Next        *domain.DownloadID `json:"next,omitzero"`
}

type SearchController struct {
	searches  *SearchService
	downloads *DownloadService
	gate      *access.FileGate
}

func NewSearchController(s *SearchService, d *DownloadService, g *access.FileGate) *SearchController {
	return &SearchController{searches: s, downloads: d, gate: g}
}

func (c *SearchController) RegisterRoutes(r *web.Router) {
	manager := web.Needs(domain.PermissionManageFiles)
	r.Post("/acquisition/searches", c.start, web.Route{Access: manager, ID: "startSearch", Summary: "Start a search; results stream to the clients that watch it, and a non-interactive one grabs on its own (file managers)"})
	r.Get("/acquisition/searches/{id}", c.get, web.Route{Access: manager, ID: "getSearch", Summary: "A search's cached state, for reconnect and refresh (file managers)"})
	r.Delete("/acquisition/searches/{id}", c.cancel, web.Route{Access: manager, ID: "cancelSearch", Summary: "Cancel a search's in-flight indexer queries (file managers)"})
	r.Post("/acquisition/searches/{id}/grab", c.grab, web.Route{Access: manager, Status: http.StatusAccepted, ID: "grabRelease", Summary: "Grab a release from the search's cached results; override grabs a rejected one (file managers; override is admin)"})
}

func (c *SearchController) start(ctx context.Context, in StartSearchRequest) (SearchResponse, error) {
	if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
		return SearchResponse{}, err
	}
	trigger := api.TriggerUserAuto
	if in.Interactive {
		trigger = api.TriggerInteractive
	}
	snapshot, err := c.searches.Start(ctx, SearchRequest{Title: in.Title, Episodes: in.Episodes, Trigger: trigger})
	return searchResponse(snapshot), err
}

func (c *SearchController) get(ctx context.Context, in SearchByID) (SearchResponse, error) {
	snapshot, err := c.managedSearch(ctx, in)
	return searchResponse(snapshot), err
}

func (c *SearchController) cancel(ctx context.Context, in SearchByID) (gusset.None, error) {
	if _, err := c.managedSearch(ctx, in); err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.searches.Cancel(in.ID)
}

func (c *SearchController) grab(ctx context.Context, in GrabRequest) (GrabResponse, error) {
	if in.Override && !in.User.Admin {
		return GrabResponse{}, errOverrideIsAdmin
	}
	if _, err := c.managedSearch(ctx, in.SearchByID); err != nil {
		return GrabResponse{}, err
	}
	result, err := c.downloads.Grab(ctx, in.ID, in.ReleaseID, in.Override)
	return GrabResponse(result), err
}

func (c *SearchController) managedSearch(ctx context.Context, in SearchByID) (SearchSnapshot, error) {
	snapshot, err := c.searches.Search(in.ID)
	if err != nil {
		return SearchSnapshot{}, err
	}
	return snapshot, c.gate.Require(ctx, in.User, snapshot.Title)
}

func searchResponse(s SearchSnapshot) SearchResponse {
	indexers := make([]SearchIndexerResponse, 0, len(s.Indexers))
	for _, run := range s.Indexers {
		indexers = append(indexers, SearchIndexerResponse{Name: run.Indexer.Name, Status: run.Status, Message: run.Message})
	}
	return SearchResponse{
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

func searchProfileResponse(p api.Profile) SearchProfileResponse {
	response := SearchProfileResponse{ID: p.ID, Name: p.Name}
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
		response.Buckets = append(response.Buckets, QualityBucketResponse{Name: itemName(item), QualityIDs: ids, MeetsCutoff: i <= p.Cutoff})
	}
	for _, score := range p.FormatScores {
		if score.Score < 0 {
			response.PenalizedFormats = append(response.PenalizedFormats, score.Name)
		}
	}
	return response
}

func itemName(item api.ProfileItem) string {
	if item.Group != nil {
		return item.Group.Name
	}
	if len(item.Qualities) > 0 {
		return item.Qualities[0].Name
	}
	return ""
}
