package controllers

import (
	"context"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// AutomaticSearchController serves the settings of automatic search, RSS and the backlog sweeps.
type AutomaticSearchController struct {
	searches *services.SearchService
}

func NewAutomaticSearchController(s *services.SearchService) *AutomaticSearchController {
	return &AutomaticSearchController{searches: s}
}

func (c *AutomaticSearchController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/acquisition/schedules", c.schedules, web.Route{Access: admin, ID: "getAcquisitionSchedules", Summary: "RSS sync, backlog sweep and pending check intervals (admin)"})
	r.Put("/acquisition/schedules", c.setSchedules, web.Route{Access: admin, ID: "setAcquisitionSchedules", Summary: "Change the RSS sync and backlog sweep intervals (admin)"})
	r.Get("/acquisition/search-options", c.searchOptions, web.Route{Access: admin, ID: "getSearchOptions", Summary: "Whether a requested or added title is searched at once (admin)"})
	r.Put("/acquisition/search-options", c.setSearchOptions, web.Route{Access: admin, ID: "setSearchOptions", Summary: "Turn searching on title add on or off (admin)"})
}

func (c *AutomaticSearchController) schedules(ctx context.Context, _ gusset.None) (dtos.SchedulesResponse, error) {
	schedules, err := c.searches.Schedules(ctx)
	return schedulesResponse(schedules), err
}

func (c *AutomaticSearchController) setSchedules(ctx context.Context, in dtos.SchedulesRequest) (dtos.SchedulesResponse, error) {
	schedules := services.Schedules{
		RSSInterval:          settings.Duration(time.Duration(in.RSSIntervalMinutes) * time.Minute),
		MissingSweepInterval: settings.Duration(time.Duration(in.MissingSweepDays) * domain.Day),
		CutoffSweepInterval:  settings.Duration(time.Duration(in.CutoffSweepDays) * domain.Day),
	}
	return schedulesResponse(schedules), c.searches.SetSchedules(ctx, schedules)
}

func schedulesResponse(s services.Schedules) dtos.SchedulesResponse {
	return dtos.SchedulesResponse{
		RSSIntervalMinutes:  int(s.RSSInterval.Std() / time.Minute),
		MissingSweepDays:    int(s.MissingSweepInterval.Std() / domain.Day),
		CutoffSweepDays:     int(s.CutoffSweepInterval.Std() / domain.Day),
		PendingCheckMinutes: int(domain.PendingCheckInterval / time.Minute),
	}
}

func (c *AutomaticSearchController) searchOptions(ctx context.Context, _ gusset.None) (dtos.SearchOptionsResponse, error) {
	on, err := c.searches.SearchOnAdd(ctx)
	return dtos.SearchOptionsResponse{SearchOnAdd: on}, err
}

func (c *AutomaticSearchController) setSearchOptions(ctx context.Context, in dtos.SearchOptionsRequest) (dtos.SearchOptionsResponse, error) {
	return dtos.SearchOptionsResponse(in), c.searches.SetSearchOnAdd(ctx, in.SearchOnAdd)
}
