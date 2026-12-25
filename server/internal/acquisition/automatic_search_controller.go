package acquisition

import (
	"context"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// SchedulesResponse is Acquisition's part of Settings → General → Schedules.
type SchedulesResponse struct {
	RSSIntervalMinutes int `json:"rssIntervalMinutes"`
	MissingSweepDays   int `json:"missingSweepDays"`
	CutoffSweepDays    int `json:"cutoffSweepDays"`
	// PendingCheckMinutes is fixed.
	PendingCheckMinutes int `json:"pendingCheckMinutes"`
}

type SchedulesRequest struct {
	RSSIntervalMinutes int `json:"rssIntervalMinutes"`
	MissingSweepDays   int `json:"missingSweepDays"`
	CutoffSweepDays    int `json:"cutoffSweepDays"`
}

// SearchOptionsResponse is Settings → Downloads "Search when a title is added".
type SearchOptionsResponse struct {
	SearchOnAdd bool `json:"searchOnAdd"`
}

type SearchOptionsRequest struct {
	SearchOnAdd bool `json:"searchOnAdd"`
}

// AutomaticSearchController serves the settings of automatic search, RSS and the backlog sweeps.
type AutomaticSearchController struct {
	searches *SearchService
}

func NewAutomaticSearchController(s *SearchService) *AutomaticSearchController {
	return &AutomaticSearchController{searches: s}
}

func (c *AutomaticSearchController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/acquisition/schedules", c.schedules, web.Route{Access: admin, ID: "getAcquisitionSchedules", Summary: "RSS sync, backlog sweep and pending check intervals (admin)"})
	r.Put("/acquisition/schedules", c.setSchedules, web.Route{Access: admin, ID: "setAcquisitionSchedules", Summary: "Change the RSS sync and backlog sweep intervals (admin)"})
	r.Get("/acquisition/search-options", c.searchOptions, web.Route{Access: admin, ID: "getSearchOptions", Summary: "Whether a requested or added title is searched at once (admin)"})
	r.Put("/acquisition/search-options", c.setSearchOptions, web.Route{Access: admin, ID: "setSearchOptions", Summary: "Turn searching on title add on or off (admin)"})
}

func (c *AutomaticSearchController) schedules(ctx context.Context, _ gusset.None) (SchedulesResponse, error) {
	schedules, err := c.searches.Schedules(ctx)
	return schedulesResponse(schedules), err
}

func (c *AutomaticSearchController) setSchedules(ctx context.Context, in SchedulesRequest) (SchedulesResponse, error) {
	schedules := Schedules{
		RSSInterval:          settings.Duration(time.Duration(in.RSSIntervalMinutes) * time.Minute),
		MissingSweepInterval: settings.Duration(time.Duration(in.MissingSweepDays) * day),
		CutoffSweepInterval:  settings.Duration(time.Duration(in.CutoffSweepDays) * day),
	}
	return schedulesResponse(schedules), c.searches.SetSchedules(ctx, schedules)
}

func schedulesResponse(s Schedules) SchedulesResponse {
	return SchedulesResponse{
		RSSIntervalMinutes:  int(s.RSSInterval.Std() / time.Minute),
		MissingSweepDays:    int(s.MissingSweepInterval.Std() / day),
		CutoffSweepDays:     int(s.CutoffSweepInterval.Std() / day),
		PendingCheckMinutes: int(PendingCheckInterval / time.Minute),
	}
}

func (c *AutomaticSearchController) searchOptions(ctx context.Context, _ gusset.None) (SearchOptionsResponse, error) {
	on, err := c.searches.SearchOnAdd(ctx)
	return SearchOptionsResponse{SearchOnAdd: on}, err
}

func (c *AutomaticSearchController) setSearchOptions(ctx context.Context, in SearchOptionsRequest) (SearchOptionsResponse, error) {
	return SearchOptionsResponse(in), c.searches.SetSearchOnAdd(ctx, in.SearchOnAdd)
}
