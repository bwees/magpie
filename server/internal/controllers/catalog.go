package controllers

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

const (
	imagesPath        = "/api/catalog/images/"
	headerCache       = "Cache-Control"
	imageCacheControl = "public, max-age=86400"

	attributionNotice = "This product uses the TMDB API but is not endorsed or certified by TMDB."
	attributionLink   = "https://www.themoviedb.org"
	svgDataURIPrefix  = "data:image/svg+xml;base64,"
)

var episodeGroupTypes = map[clients.TmdbEpisodeGroupType]domain.EpisodeGroupType{
	clients.TmdbGroupOriginalAirDate: domain.EpisodeGroupTypeOriginalAirDate,
	clients.TmdbGroupAbsolute:        domain.EpisodeGroupTypeAbsolute,
	clients.TmdbGroupDVD:             domain.EpisodeGroupTypeDVD,
	clients.TmdbGroupDigital:         domain.EpisodeGroupTypeDigital,
	clients.TmdbGroupStoryArc:        domain.EpisodeGroupTypeStoryArc,
	clients.TmdbGroupProduction:      domain.EpisodeGroupTypeProduction,
	clients.TmdbGroupTV:              domain.EpisodeGroupTypeTV,
}

//go:embed tmdb-logo.svg
var tmdbLogo []byte

type CatalogController struct {
	service *services.CatalogService
}

func NewCatalogController(s *services.CatalogService) *CatalogController {
	return &CatalogController{service: s}
}

func (c *CatalogController) RegisterRoutes(r *web.Router) {
	admin, signedIn := web.Needs(domain.PermissionAdmin), web.SignedIn()
	r.Get("/catalog/titles", c.listTitles, web.Route{Access: signedIn, ID: "listTitles", Summary: "List Titles in the library"})
	r.Get("/catalog/titles/{id}", c.getTitle, web.Route{Access: signedIn, ID: "getTitle", Summary: "Get one Title with its seasons and episodes"})
	r.Patch("/catalog/titles/{id}", c.updateTitle, web.Route{Access: admin, ID: "updateTitle", Summary: "Change a Title's profile or monitoring (admin)"})
	r.Post("/catalog/titles/{id}/refresh", c.refreshTitle, web.Route{Access: admin, Status: http.StatusAccepted, ID: "refreshTitle", Summary: "Refresh a Title's metadata and images from TMDB now (admin)"})
	r.Put("/catalog/titles/monitoring", c.setScopeMonitored, web.Route{Access: admin, ID: "setScopeMonitored", Summary: "Monitor or unmonitor a movie, some seasons, or a whole series; an empty series scope is rejected (admin)"})
	r.Patch("/catalog/titles/{id}/seasons/{n}", c.updateSeason, web.Route{Access: admin, ID: "updateSeason", Summary: "Monitor or unmonitor a season and all its episodes (admin)"})
	r.Patch("/catalog/titles/{id}/episodes/{episodeId}", c.updateEpisode, web.Route{Access: admin, ID: "updateEpisode", Summary: "Monitor or unmonitor one episode (admin)"})
	r.Get("/catalog/titles/{id}/episode-groups", c.listEpisodeGroups, web.Route{Access: signedIn, ID: "listEpisodeGroups", Summary: "List TMDB's episode groups for a series"})
	r.Put("/catalog/titles/{id}/episode-group", c.selectEpisodeGroup, web.Route{Access: admin, ID: "selectEpisodeGroup", Summary: "Number a series by a TMDB episode group, or by aired order for an empty ID (admin)"})
	r.Put("/catalog/titles/{id}/languages", c.updateTitleLanguages, web.Route{Access: admin, ID: "updateTitleLanguages", Summary: "Set or clear a Title's wanted-languages override (admin)"})
	r.Get("/catalog/languages", c.getLanguages, web.Route{Access: signedIn, ID: "getWantedLanguages", Summary: "Get the global wanted languages and the languages a list may hold"})
	r.Put("/catalog/languages", c.updateLanguages, web.Route{Access: admin, ID: "updateWantedLanguages", Summary: "Replace the global wanted languages, most wanted first (admin)"})
	r.Delete("/catalog/titles/{id}", c.removeTitle, web.Route{Access: admin, ID: "removeTitle", Summary: "Remove a Title from Magpie for every user and delete its files from disk (admin)"})
	r.Get("/catalog/images/{titleId}/{kind}", c.image, web.Route{Access: signedIn, ID: "getTitleImage", Summary: "Serve a cached poster, backdrop or logo, resized to the width asked for"})
	r.Get("/catalog/discover", c.discover, web.Route{Access: signedIn, ID: "discoverTitles", Summary: "Search TMDB, or list this week's trending titles for an empty query"})
	r.Get("/catalog/discover/{kind}/{tmdbId}", c.discoverDetail, web.Route{Access: signedIn, ID: "getDiscoverDetail", Summary: "One movie or series with its seasons, from the library when tracked, else from TMDB"})
	r.Get("/catalog/settings", c.getSettings, web.Route{Access: signedIn, ID: "getCatalogSettings", Summary: "Get the metadata language and release region"})
	r.Put("/catalog/settings", c.updateSettings, web.Route{Access: admin, ID: "updateCatalogSettings", Summary: "Set the metadata language and release region (admin)"})
	r.Get("/catalog/attribution", c.attribution, web.Route{Access: signedIn, ID: "getAttribution", Summary: "TMDB logo and notice for the About page"})
}

func (c *CatalogController) listTitles(ctx context.Context, in dtos.ListTitlesRequest) ([]dtos.TitleResponse, error) {
	views, err := c.service.Titles(ctx, repositories.TitleQuery{
		Filter: domain.TitleFilter{Kind: in.Kind, Monitored: in.Monitored, Released: in.Released, IDs: in.IDs},
		Search: in.Search, Sort: in.Sort,
	})
	response := make([]dtos.TitleResponse, 0, len(views))
	for _, v := range views {
		response = append(response, titleResponse(v))
	}
	return response, err
}

func (c *CatalogController) getTitle(ctx context.Context, in dtos.CatalogTitleByID) (dtos.TitleResponse, error) {
	view, err := c.service.Title(ctx, in.ID)
	return titleResponse(view), err
}

func (c *CatalogController) updateTitle(ctx context.Context, in dtos.UpdateTitleRequest) (dtos.TitleResponse, error) {
	view, err := c.service.UpdateTitle(ctx, in.ID, services.TitleUpdate{
		Profile: in.ProfileID, Monitored: in.Monitored,
		MonitorFutureSeasons: in.MonitorFutureSeasons, AllowUpgrades: in.AllowUpgrades,
	})
	return titleResponse(view), err
}

func (c *CatalogController) refreshTitle(ctx context.Context, in dtos.CatalogTitleByID) (dtos.RefreshTitleResponse, error) {
	return dtos.RefreshTitleResponse{Queued: true}, c.service.QueueRefresh(ctx, in.ID)
}

func (c *CatalogController) updateSeason(ctx context.Context, in dtos.UpdateSeasonRequest) (dtos.TitleResponse, error) {
	view, err := c.service.SetSeasonMonitored(ctx, in.ID, in.Season, in.Monitored)
	return titleResponse(view), err
}

func (c *CatalogController) setScopeMonitored(ctx context.Context, in dtos.SetScopeMonitoredRequest) (dtos.TitleResponse, error) {
	view, err := c.service.SetScopeMonitored(ctx, in.Scope, in.Monitored)
	return titleResponse(view), err
}

func (c *CatalogController) updateEpisode(ctx context.Context, in dtos.UpdateEpisodeRequest) (dtos.TitleResponse, error) {
	view, err := c.service.SetEpisodeMonitored(ctx, in.ID, in.EpisodeID, in.Monitored)
	return titleResponse(view), err
}

func (c *CatalogController) listEpisodeGroups(ctx context.Context, in dtos.CatalogTitleByID) ([]dtos.EpisodeGroupResponse, error) {
	groups, err := c.service.EpisodeGroups(ctx, in.ID)
	response := make([]dtos.EpisodeGroupResponse, 0, len(groups))
	for _, g := range groups {
		kind, ok := episodeGroupTypes[g.Type]
		if !ok {
			kind = domain.EpisodeGroupTypeUnknown
		}
		response = append(response, dtos.EpisodeGroupResponse{ID: g.ID, Name: g.Name, Type: kind, EpisodeCount: g.EpisodeCount, GroupCount: g.GroupCount})
	}
	return response, err
}

func (c *CatalogController) selectEpisodeGroup(ctx context.Context, in dtos.SelectEpisodeGroupRequest) (dtos.TitleResponse, error) {
	view, err := c.service.SelectEpisodeGroup(ctx, in.ID, in.GroupID)
	return titleResponse(view), err
}

func (c *CatalogController) updateTitleLanguages(ctx context.Context, in dtos.UpdateTitleLanguagesRequest) (dtos.TitleResponse, error) {
	var override []domain.WantedLanguage
	if in.Languages != nil {
		override = wantedLanguages(*in.Languages)
	}
	view, err := c.service.SetTitleLanguages(ctx, in.ID, override)
	return titleResponse(view), err
}

func (c *CatalogController) getLanguages(ctx context.Context, _ gusset.None) (dtos.WantedLanguagesResponse, error) {
	langs, err := c.service.GlobalLanguages(ctx)
	return languagesResponse(langs), err
}

func (c *CatalogController) updateLanguages(ctx context.Context, in dtos.UpdateWantedLanguagesRequest) (dtos.WantedLanguagesResponse, error) {
	langs, err := c.service.SetGlobalLanguages(ctx, wantedLanguages(in.Languages))
	return languagesResponse(langs), err
}

func wantedLanguages(entries []dtos.WantedLanguageEntry) []domain.WantedLanguage {
	langs := make([]domain.WantedLanguage, 0, len(entries))
	for _, e := range entries {
		langs = append(langs, domain.WantedLanguage(e))
	}
	return langs
}

func languageEntries(langs []domain.WantedLanguage) []dtos.WantedLanguageEntry {
	entries := make([]dtos.WantedLanguageEntry, 0, len(langs))
	for _, l := range langs {
		entries = append(entries, dtos.WantedLanguageEntry(l))
	}
	return entries
}

func languagesResponse(langs []domain.WantedLanguage) dtos.WantedLanguagesResponse {
	response := dtos.WantedLanguagesResponse{Languages: languageEntries(langs), Available: make([]dtos.LanguageOptionResponse, 0, len(services.LanguageOptions))}
	for _, option := range services.LanguageOptions {
		response.Available = append(response.Available, dtos.LanguageOptionResponse(option))
	}
	return response
}

func (c *CatalogController) removeTitle(ctx context.Context, in dtos.CatalogTitleByID) (dtos.RemoveTitleResponse, error) {
	return dtos.RemoveTitleResponse(in), c.service.RemoveTitle(ctx, in.ID)
}

// image lets a browser keep an image for a day, because a page can show thousands of posters. After that, the
// browser asks with the ETag.
func (c *CatalogController) image(ctx context.Context, in dtos.TitleImageRequest) (web.Response[web.File], error) {
	file, err := c.service.Image(ctx, in.ID, in.Kind, in.Width)
	if err != nil {
		return web.Response[web.File]{}, err
	}
	info, err := file.Stat()
	if err != nil {
		return web.Response[web.File]{}, errors.Join(err, file.Close())
	}
	return web.Response[web.File]{
		Body:   web.File{Name: info.Name(), Modified: info.ModTime(), Content: file},
		Header: http.Header{headerCache: {imageCacheControl}},
	}, nil
}

func (c *CatalogController) discover(ctx context.Context, in dtos.DiscoverRequest) (dtos.DiscoverResponse, error) {
	items, err := c.service.Discover(ctx, in.Search)
	response := dtos.DiscoverResponse{Trending: strings.TrimSpace(in.Search) == "", Items: make([]dtos.DiscoverItemResponse, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, discoverItemResponse(item))
	}
	return response, err
}

func discoverItemResponse(item services.DiscoverItem) dtos.DiscoverItemResponse {
	entry := dtos.DiscoverItemResponse{
		TmdbID:    item.Item.ID,
		Kind:      item.Item.Kind,
		Name:      item.Item.Name,
		Year:      item.Item.Year,
		Overview:  item.Item.Overview,
		InLibrary: item.Title != nil,
		TitleID:   item.Title,
	}
	if item.PosterURL != "" {
		entry.PosterURL = &item.PosterURL
	}
	return entry
}

func (c *CatalogController) discoverDetail(ctx context.Context, in dtos.DiscoverDetailRequest) (dtos.DiscoverDetailResponse, error) {
	detail, err := c.service.DiscoverDetail(ctx, in.Kind, in.TmdbID)
	response := dtos.DiscoverDetailResponse{DiscoverItemResponse: discoverItemResponse(detail.DiscoverItem), Seasons: make([]dtos.DiscoverSeasonResponse, 0, len(detail.Seasons))}
	if detail.View != nil {
		response.PosterURL = titleResponse(*detail.View).Images.Poster
	}
	for _, season := range detail.Seasons {
		response.Seasons = append(response.Seasons, dtos.DiscoverSeasonResponse{Number: season.Number, EpisodeCount: season.Episodes, Monitored: season.Monitored})
	}
	return response, err
}

func (c *CatalogController) getSettings(ctx context.Context, _ gusset.None) (dtos.CatalogSettingsResponse, error) {
	m, err := c.service.Settings(ctx)
	return dtos.CatalogSettingsResponse(m), err
}

func (c *CatalogController) updateSettings(ctx context.Context, in dtos.UpdateCatalogSettingsRequest) (dtos.CatalogSettingsResponse, error) {
	m, err := c.service.UpdateSettings(ctx, services.MetadataSettings(in))
	return dtos.CatalogSettingsResponse(m), err
}

func (c *CatalogController) attribution(context.Context, gusset.None) (dtos.AttributionResponse, error) {
	return dtos.AttributionResponse{
		Notice:  attributionNotice,
		LogoURL: svgDataURIPrefix + base64.StdEncoding.EncodeToString(tmdbLogo),
		Link:    attributionLink,
	}, nil
}

func titleResponse(v services.TitleView) dtos.TitleResponse {
	r := dtos.TitleResponse{
		ID:                   v.ID,
		Kind:                 v.Kind,
		TmdbID:               v.External.Tmdb,
		TvdbID:               v.External.Tvdb,
		ImdbID:               v.External.Imdb,
		Name:                 v.Name,
		OriginalName:         v.OriginalName,
		Overview:             v.Overview,
		Year:                 v.Year,
		RuntimeMinutes:       v.RuntimeMinutes,
		OriginalLanguage:     v.OriginalLanguage,
		SeriesStatus:         v.SeriesStatus,
		ProfileID:            v.Profile,
		Monitored:            v.Monitored,
		MonitorFutureSeasons: v.MonitorFutureSeasons,
		AllowUpgrades:        v.AllowUpgrades,
		Released:             v.Released,
		ReleasedAt:           v.ReleasedAt,
		ReleaseDates:         dtos.ReleaseDatesResponse(v.Dates),
		Origin:               v.Origin,
		RequestedBy:          v.RequestedBy,
		AddedAt:              v.AddedAt,
		EpisodeGroupID:       v.EpisodeGroupID,
		Seasons:              make([]dtos.SeasonResponse, 0, len(v.Seasons)),
	}
	if v.LanguagesOverride != nil {
		r.LanguagesOverride = services.Ptr(languageEntries(v.LanguagesOverride))
	}
	for _, kind := range v.Images {
		url := imagesPath + string(v.ID) + "/" + kind
		switch kind {
		case domain.ImageKindPoster:
			r.Images.Poster = &url
		case domain.ImageKindBackdrop:
			r.Images.Backdrop = &url
		case domain.ImageKindLogo:
			r.Images.Logo = &url
		}
	}
	if v.Series != nil {
		r.SeasonCount, r.WantedEpisodeCount = v.Series.Seasons, v.Series.WantedEpisodes
		if next := v.Series.Next; next != nil && next.AirDate != nil {
			r.NextEpisode = &dtos.NextEpisodeResponse{Season: next.Season, Number: next.Number, AirDate: *next.AirDate}
		}
	}
	for _, s := range v.Seasons {
		season := dtos.SeasonResponse{Number: s.Number, Monitored: s.Monitored, Episodes: make([]dtos.EpisodeResponse, 0, len(s.Episodes))}
		for _, e := range s.Episodes {
			season.Episodes = append(season.Episodes, dtos.EpisodeResponse{
				ID: e.ID, Season: e.Season, Number: e.Number, AiredSeason: e.AiredSeason, AiredNumber: e.AiredNumber,
				Name: e.Name, AirDate: e.AirDate, RuntimeMinutes: e.RuntimeMinutes, Monitored: e.Monitored, Released: e.Released,
			})
		}
		r.Seasons = append(r.Seasons, season)
	}
	return r
}
