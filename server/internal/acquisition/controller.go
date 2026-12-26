package acquisition

import (
	"context"
	"errors"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var (
	ErrProwlarrUnauthorized = apperr.New(apperr.KindUnavailable, "prowlarr_unauthorized", "Prowlarr rejected the API key")
	ErrProwlarrUnavailable  = apperr.New(apperr.KindUnavailable, "prowlarr_unavailable", "Prowlarr is unreachable")
)

type IndexerCapsResponse struct {
	MovieSearch bool           `json:"movieSearch"`
	MovieParams []TorznabParam `json:"movieParams"`
	TVSearch    bool           `json:"tvSearch"`
	TVParams    []TorznabParam `json:"tvParams"`
	Categories  []int          `json:"categories"`
}

type IndexerResponse struct {
	ID                int                 `json:"id"`
	Name              string              `json:"name"`
	Privacy           IndexerPrivacy      `json:"privacy"`
	Status            IndexerStatus       `json:"status"`
	LastError         string              `json:"lastError"`
	FailingSince      *time.Time          `json:"failingSince,omitzero"`
	AverageResponseMs int64               `json:"averageResponseMs"`
	LastOKAt          *time.Time          `json:"lastOkAt,omitzero"`
	Caps              IndexerCapsResponse `json:"caps"`
	Priority          int                 `json:"priority"`
	MinSeeders        int                 `json:"minSeeders"`
	SeedingOverride   SeedingOverride     `json:"seedingOverride"`
	SeedRatio         *float64            `json:"seedRatio,omitzero"`
	SeedDays          *int                `json:"seedDays,omitzero"`
}

type IndexerListResponse struct {
	Indexers []IndexerResponse `json:"indexers"`
	// ProwlarrURL is "" when no Prowlarr connection is set up.
	ProwlarrURL string `json:"prowlarrUrl"`
	// LastSyncedAt is the latest sync attempt since the server started.
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitzero"`
	// SyncError is set when that attempt failed, e.g. Prowlarr was unreachable.
	SyncError string `json:"syncError,omitzero"`
}

// UpdateIndexerRequest replaces Magpie's settings for one indexer. Omitted seeding goals use the global goal.
type UpdateIndexerRequest struct {
	// ID is Prowlarr's.
	ID              int             `path:"id"`
	Priority        int             `json:"priority"`
	MinSeeders      int             `json:"minSeeders"`
	SeedingOverride SeedingOverride `json:"seedingOverride"`
	SeedRatio       *float64        `json:"seedRatio,omitzero"`
	SeedDays        *int            `json:"seedDays,omitzero"`
}

type IndexerOptionsResponse struct {
	SyncIntervalMinutes  int `json:"syncIntervalMinutes"`
	SearchTimeoutSeconds int `json:"searchTimeoutSeconds"`
	ResultCacheMinutes   int `json:"resultCacheMinutes"`
}

type IndexerOptionsRequest struct {
	SyncIntervalMinutes  int `json:"syncIntervalMinutes"`
	SearchTimeoutSeconds int `json:"searchTimeoutSeconds"`
	ResultCacheMinutes   int `json:"resultCacheMinutes"`
}

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/acquisition/indexers", c.listIndexers, web.Route{Access: admin, ID: "listIndexers", Summary: "List Prowlarr's indexers with Magpie's settings (admin)"})
	r.Put("/acquisition/indexers/{id}", c.updateIndexer, web.Route{Access: admin, ID: "updateIndexer", Summary: "Replace Magpie's settings for one indexer (admin)"})
	r.Post("/acquisition/indexers/sync", c.syncIndexers, web.Route{Access: admin, Status: http.StatusOK, ID: "syncIndexers", Summary: "Pull the indexer list from Prowlarr now (admin)"})
	r.Get("/acquisition/indexer-options", c.indexerOptions, web.Route{Access: admin, ID: "getIndexerOptions", Summary: "Sync interval, search timeout and result cache for all indexers (admin)"})
	r.Put("/acquisition/indexer-options", c.setIndexerOptions, web.Route{Access: admin, ID: "setIndexerOptions", Summary: "Change the options that apply to all indexers (admin)"})
}

func (c *Controller) listIndexers(ctx context.Context, _ gusset.None) (IndexerListResponse, error) {
	list, err := c.service.Indexers(ctx)
	return listResponse(list), err
}

func (c *Controller) syncIndexers(ctx context.Context, _ gusset.None) (IndexerListResponse, error) {
	if err := c.service.SyncIndexers(ctx); err != nil {
		return IndexerListResponse{}, prowlarrError(err)
	}
	return c.listIndexers(ctx, gusset.None{})
}

func (c *Controller) updateIndexer(ctx context.Context, in UpdateIndexerRequest) (IndexerResponse, error) {
	ix, err := c.service.UpdateIndexer(ctx, in.ID, IndexerSettings{
		Priority: in.Priority, MinSeeders: in.MinSeeders, SeedingOverride: in.SeedingOverride, SeedRatio: in.SeedRatio, SeedDays: in.SeedDays,
	})
	return indexerResponse(ix), err
}

func (c *Controller) indexerOptions(ctx context.Context, _ gusset.None) (IndexerOptionsResponse, error) {
	options, err := c.service.IndexerOptions(ctx)
	return optionsResponse(options), err
}

func (c *Controller) setIndexerOptions(ctx context.Context, in IndexerOptionsRequest) (IndexerOptionsResponse, error) {
	options := IndexerOptions{
		SyncInterval:  settings.Duration(time.Duration(in.SyncIntervalMinutes) * time.Minute),
		SearchTimeout: settings.Duration(time.Duration(in.SearchTimeoutSeconds) * time.Second),
		ResultCache:   settings.Duration(time.Duration(in.ResultCacheMinutes) * time.Minute),
	}
	return optionsResponse(options), c.service.SetIndexerOptions(ctx, options)
}

// prowlarrError is what a person sees when a sync that they asked for failed.
func prowlarrError(err error) error {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return ErrProwlarrUnauthorized
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrTimeout):
		return ErrProwlarrUnavailable.With("%s", syncErrorMessage(err))
	}
	return err
}

// syncErrorMessage is what the Indexers page shows when a sync failed.
func syncErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUnauthorized):
		return "Prowlarr rejected the API key"
	case errors.Is(err, ErrTimeout):
		return "Prowlarr didn't answer in time"
	case errors.Is(err, ErrUnavailable):
		return "Prowlarr is unreachable: " + rootCause(err).Error()
	}
	return "Indexer sync failed"
}

// rootCause follows the last wrapped error down, so "acquisition: service unavailable: Get …: dial tcp …:
// connection refused" becomes "connection refused".
func rootCause(err error) error {
	for {
		var next error
		switch wrapped := err.(type) {
		case interface{ Unwrap() error }:
			next = wrapped.Unwrap()
		case interface{ Unwrap() []error }:
			if all := wrapped.Unwrap(); len(all) > 0 {
				next = all[len(all)-1]
			}
		}
		if next == nil {
			return err
		}
		err = next
	}
}

func listResponse(list IndexerList) IndexerListResponse {
	response := IndexerListResponse{
		Indexers:    make([]IndexerResponse, 0, len(list.Indexers)),
		ProwlarrURL: list.WebURL,
		SyncError:   syncErrorMessage(list.LastSync.Err),
	}
	if !list.LastSync.At.IsZero() {
		response.LastSyncedAt = &list.LastSync.At
	}
	for _, ix := range list.Indexers {
		response.Indexers = append(response.Indexers, indexerResponse(ix))
	}
	return response
}

func indexerResponse(ix Indexer) IndexerResponse {
	return IndexerResponse{
		ID:                ix.ProwlarrID,
		Name:              ix.Name,
		Privacy:           ix.Privacy,
		Status:            ix.Status,
		LastError:         ix.LastError,
		FailingSince:      ix.FailingSince,
		AverageResponseMs: ix.AverageResponse.Milliseconds(),
		LastOKAt:          ix.LastOKAt,
		Caps: IndexerCapsResponse{
			MovieSearch: ix.Caps.MovieSearch,
			MovieParams: ix.Caps.MovieParams,
			TVSearch:    ix.Caps.TVSearch,
			TVParams:    ix.Caps.TVParams,
			Categories:  ix.Caps.Categories,
		},
		Priority:        ix.Settings.Priority,
		MinSeeders:      ix.Settings.MinSeeders,
		SeedingOverride: ix.Settings.SeedingOverride,
		SeedRatio:       ix.Settings.SeedRatio,
		SeedDays:        ix.Settings.SeedDays,
	}
}

func optionsResponse(o IndexerOptions) IndexerOptionsResponse {
	return IndexerOptionsResponse{
		SyncIntervalMinutes:  int(o.SyncInterval.Std() / time.Minute),
		SearchTimeoutSeconds: int(o.SearchTimeout.Std() / time.Second),
		ResultCacheMinutes:   int(o.ResultCache.Std() / time.Minute),
	}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
