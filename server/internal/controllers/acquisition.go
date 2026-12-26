package controllers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/utils"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var (
	ErrProwlarrUnauthorized = apperr.New(apperr.KindUnavailable, "prowlarr_unauthorized", "Prowlarr rejected the API key")
	ErrProwlarrUnavailable  = apperr.New(apperr.KindUnavailable, "prowlarr_unavailable", "Prowlarr is unreachable")
)

type IndexerController struct {
	service *services.IndexerService
}

func NewIndexerController(s *services.IndexerService) *IndexerController {
	return &IndexerController{service: s}
}

func (c *IndexerController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/acquisition/indexers", c.listIndexers, web.Route{Access: admin, ID: "listIndexers", Summary: "List Prowlarr's indexers with Magpie's settings (admin)"})
	r.Put("/acquisition/indexers/{id}", c.updateIndexer, web.Route{Access: admin, ID: "updateIndexer", Summary: "Replace Magpie's settings for one indexer (admin)"})
	r.Post("/acquisition/indexers/sync", c.syncIndexers, web.Route{Access: admin, Status: http.StatusOK, ID: "syncIndexers", Summary: "Pull the indexer list from Prowlarr now (admin)"})
	r.Get("/acquisition/indexer-options", c.indexerOptions, web.Route{Access: admin, ID: "getIndexerOptions", Summary: "Sync interval, search timeout and result cache for all indexers (admin)"})
	r.Put("/acquisition/indexer-options", c.setIndexerOptions, web.Route{Access: admin, ID: "setIndexerOptions", Summary: "Change the options that apply to all indexers (admin)"})
}

func (c *IndexerController) listIndexers(ctx context.Context, _ gusset.None) (dtos.IndexerListResponse, error) {
	list, err := c.service.Indexers(ctx)
	return listResponse(list), err
}

func (c *IndexerController) syncIndexers(ctx context.Context, _ gusset.None) (dtos.IndexerListResponse, error) {
	if err := c.service.SyncIndexers(ctx); err != nil {
		return dtos.IndexerListResponse{}, prowlarrError(err)
	}
	return c.listIndexers(ctx, gusset.None{})
}

func (c *IndexerController) updateIndexer(ctx context.Context, in dtos.UpdateIndexerRequest) (dtos.IndexerResponse, error) {
	ix, err := c.service.UpdateIndexer(ctx, in.ID, domain.IndexerSettings{
		Priority: in.Priority, MinSeeders: in.MinSeeders, SeedingOverride: in.SeedingOverride, SeedRatio: in.SeedRatio, SeedDays: in.SeedDays,
	})
	return indexerResponse(ix), err
}

func (c *IndexerController) indexerOptions(ctx context.Context, _ gusset.None) (dtos.IndexerOptionsResponse, error) {
	options, err := c.service.IndexerOptions(ctx)
	return optionsResponse(options), err
}

func (c *IndexerController) setIndexerOptions(ctx context.Context, in dtos.IndexerOptionsRequest) (dtos.IndexerOptionsResponse, error) {
	options := services.IndexerOptions{
		SyncInterval:  settings.Duration(time.Duration(in.SyncIntervalMinutes) * time.Minute),
		SearchTimeout: settings.Duration(time.Duration(in.SearchTimeoutSeconds) * time.Second),
		ResultCache:   settings.Duration(time.Duration(in.ResultCacheMinutes) * time.Minute),
	}
	return optionsResponse(options), c.service.SetIndexerOptions(ctx, options)
}

// prowlarrError is what a person sees when a sync that they asked for failed.
func prowlarrError(err error) error {
	switch {
	case errors.Is(err, clients.ErrUnauthorized):
		return ErrProwlarrUnauthorized
	case errors.Is(err, clients.ErrDownloadServiceUnavailable), errors.Is(err, clients.ErrTimeout):
		return ErrProwlarrUnavailable.With("%s", syncErrorMessage(err))
	}
	return err
}

// syncErrorMessage is what the Indexers page shows when a sync failed.
func syncErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, clients.ErrUnauthorized):
		return "Prowlarr rejected the API key"
	case errors.Is(err, clients.ErrTimeout):
		return "Prowlarr didn't answer in time"
	case errors.Is(err, clients.ErrDownloadServiceUnavailable):
		return "Prowlarr is unreachable: " + utils.RootCause(err).Error()
	}
	return "Indexer sync failed"
}

func listResponse(list services.IndexerList) dtos.IndexerListResponse {
	response := dtos.IndexerListResponse{
		Indexers:    make([]dtos.IndexerResponse, 0, len(list.Indexers)),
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

func indexerResponse(ix domain.Indexer) dtos.IndexerResponse {
	return dtos.IndexerResponse{
		ID:                ix.ProwlarrID,
		Name:              ix.Name,
		Privacy:           ix.Privacy,
		Status:            ix.Status,
		LastError:         ix.LastError,
		FailingSince:      ix.FailingSince,
		AverageResponseMs: ix.AverageResponse.Milliseconds(),
		LastOKAt:          ix.LastOKAt,
		Caps: dtos.IndexerCapsResponse{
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

func optionsResponse(o services.IndexerOptions) dtos.IndexerOptionsResponse {
	return dtos.IndexerOptionsResponse{
		SyncIntervalMinutes:  int(o.SyncInterval.Std() / time.Minute),
		SearchTimeoutSeconds: int(o.SearchTimeout.Std() / time.Second),
		ResultCacheMinutes:   int(o.ResultCache.Std() / time.Minute),
	}
}
