package catalog

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"magpie/internal/catalog/api"
	"magpie/internal/domain"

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

// EpisodeGroupType names TMDB's episode group types.
type EpisodeGroupType string

const (
	EpisodeGroupTypeOriginalAirDate EpisodeGroupType = "ORIGINAL_AIR_DATE"
	EpisodeGroupTypeAbsolute        EpisodeGroupType = "ABSOLUTE"
	EpisodeGroupTypeDVD             EpisodeGroupType = "DVD"
	EpisodeGroupTypeDigital         EpisodeGroupType = "DIGITAL"
	EpisodeGroupTypeStoryArc        EpisodeGroupType = "STORY_ARC"
	EpisodeGroupTypeProduction      EpisodeGroupType = "PRODUCTION"
	EpisodeGroupTypeTV              EpisodeGroupType = "TV"
	EpisodeGroupTypeUnknown         EpisodeGroupType = "UNKNOWN"
)

func (EpisodeGroupType) Values() []EpisodeGroupType {
	return []EpisodeGroupType{
		EpisodeGroupTypeOriginalAirDate, EpisodeGroupTypeAbsolute, EpisodeGroupTypeDVD, EpisodeGroupTypeDigital,
		EpisodeGroupTypeStoryArc, EpisodeGroupTypeProduction, EpisodeGroupTypeTV, EpisodeGroupTypeUnknown,
	}
}

var episodeGroupTypes = map[TmdbEpisodeGroupType]EpisodeGroupType{
	TmdbGroupOriginalAirDate: EpisodeGroupTypeOriginalAirDate,
	TmdbGroupAbsolute:        EpisodeGroupTypeAbsolute,
	TmdbGroupDVD:             EpisodeGroupTypeDVD,
	TmdbGroupDigital:         EpisodeGroupTypeDigital,
	TmdbGroupStoryArc:        EpisodeGroupTypeStoryArc,
	TmdbGroupProduction:      EpisodeGroupTypeProduction,
	TmdbGroupTV:              EpisodeGroupTypeTV,
}

//go:embed tmdb-logo.svg
var tmdbLogo []byte

type ListTitlesRequest struct {
	Search    string            `query:"q" doc:"Match the name, original name or an alias"`
	Kind      *domain.MediaKind `query:"kind"`
	Monitored *bool             `query:"monitored" doc:"Only monitored (true) or unmonitored (false) Titles"`
	Released  *bool             `query:"released" doc:"Only released (true) or unreleased (false) Titles"`
	IDs       []domain.TitleID  `query:"ids" maxItems:"500" doc:"Only these Titles"`
	Sort      TitleSort         `query:"sort" default:"NAME" doc:"NAME, ADDED (newest first), YEAR (newest first) or NEXT_AIRING (soonest next episode first)"`
}

type CatalogTitleByID struct {
	ID domain.TitleID `path:"id"`
}

type TitleImageRequest struct {
	ID    domain.TitleID `path:"titleId"`
	Kind  string         `path:"kind" doc:"POSTER, BACKDROP or LOGO"`
	Width int            `query:"w" minimum:"1" doc:"Width in pixels; rounds up to a cached size"`
}

type DiscoverRequest struct {
	Search string `query:"q" doc:"Search text; empty for trending"`
}

type DiscoverDetailRequest struct {
	Kind   domain.MediaKind `path:"kind"`
	TmdbID domain.TmdbID    `path:"tmdbId" minimum:"1"`
}

type ReleaseDatesResponse struct {
	Theatrical *time.Time `json:"theatrical"`
	Digital    *time.Time `json:"digital"`
	Physical   *time.Time `json:"physical"`
}

// TitleImagesResponse holds image URLs for cached images; add ?w= for a resized copy.
type TitleImagesResponse struct {
	Poster   *string `json:"poster"`
	Backdrop *string `json:"backdrop"`
	Logo     *string `json:"logo"`
}

type EpisodeResponse struct {
	ID             domain.EpisodeID `json:"id"`
	Season         int              `json:"season"`
	Number         int              `json:"number"`
	AiredSeason    int              `json:"airedSeason"`
	AiredNumber    int              `json:"airedNumber"`
	Name           string           `json:"name"`
	AirDate        *time.Time       `json:"airDate"`
	RuntimeMinutes int              `json:"runtimeMinutes"`
	Monitored      bool             `json:"monitored"`
	Released       bool             `json:"released"`
}

type SeasonResponse struct {
	Number    int               `json:"number"`
	Monitored bool              `json:"monitored"`
	Episodes  []EpisodeResponse `json:"episodes"`
}

type TitleResponse struct {
	ID                   domain.TitleID   `json:"id"`
	Kind                 domain.MediaKind `json:"kind"`
	TmdbID               domain.TmdbID    `json:"tmdbId"`
	TvdbID               *string          `json:"tvdbId"`
	ImdbID               *string          `json:"imdbId"`
	Name                 string           `json:"name"`
	OriginalName         string           `json:"originalName"`
	Overview             string           `json:"overview"`
	Year                 int              `json:"year"`
	RuntimeMinutes       int              `json:"runtimeMinutes"`
	OriginalLanguage     domain.Language  `json:"originalLanguage"`
	SeriesStatus         string           `json:"seriesStatus"`
	ProfileID            domain.ProfileID `json:"profileId"`
	Monitored            bool             `json:"monitored"`
	MonitorFutureSeasons bool             `json:"monitorFutureSeasons"`
	// AllowUpgrades keeps upgrading this title while upgrades are turned off in Settings → Quality.
	AllowUpgrades bool                 `json:"allowUpgrades"`
	Released      bool                 `json:"released"`
	ReleasedAt    *time.Time           `json:"releasedAt"`
	ReleaseDates  ReleaseDatesResponse `json:"releaseDates"`
	Origin        domain.Origin        `json:"origin"`
	RequestedBy   *domain.UserID       `json:"requestedBy"`
	AddedAt       time.Time            `json:"addedAt"`
	Images        TitleImagesResponse  `json:"images"`
	// EpisodeGroupID is the TMDB episode group numbering the episodes; "" is aired order.
	EpisodeGroupID string `json:"episodeGroupId"`
	// LanguagesOverride is null when the Title uses the global wanted languages.
	LanguagesOverride *[]WantedLanguageEntry `json:"languagesOverride"`
	// Seasons is empty for movies and in lists.
	Seasons []SeasonResponse `json:"seasons"`
	// SeasonCount counts a series' numbered seasons, without specials; 0 for movies.
	SeasonCount int `json:"seasonCount"`
	// WantedEpisodeCount counts a monitored series' monitored, released episodes; 0 for movies.
	WantedEpisodeCount int `json:"wantedEpisodeCount"`
	// NextEpisode is a series' first announced episode not yet released; left out when none is, and for movies.
	NextEpisode *NextEpisodeResponse `json:"nextEpisode,omitzero"`
}

type NextEpisodeResponse struct {
	Season  int       `json:"season"`
	Number  int       `json:"number"`
	AirDate time.Time `json:"airDate"`
}

type WantedLanguageEntry struct {
	// Language is an ISO 639-1 code.
	Language domain.Language `json:"language"`
	// Forced also wants a forced track.
	Forced bool `json:"forced"`
	// HearingImpaired accepts the hearing-impaired variant.
	HearingImpaired bool `json:"hearingImpaired"`
}

type LanguageOptionResponse struct {
	Code domain.Language `json:"code"`
	Name string          `json:"name"`
}

type WantedLanguagesResponse struct {
	// Languages is the global list, most wanted first.
	Languages []WantedLanguageEntry `json:"languages"`
	// Available lists the ISO 639-1 languages a list may hold.
	Available []LanguageOptionResponse `json:"available"`
}

type UpdateWantedLanguagesRequest struct {
	Languages []WantedLanguageEntry `json:"languages"`
}

type UpdateTitleLanguagesRequest struct {
	CatalogTitleByID
	// Languages overrides the global list for this Title; null goes back to the global list.
	Languages *[]WantedLanguageEntry `json:"languages"`
}

type UpdateSeasonRequest struct {
	CatalogTitleByID
	Season    int  `path:"n" doc:"Season number in the current numbering"`
	Monitored bool `json:"monitored,omitzero"`
}

type UpdateEpisodeRequest struct {
	CatalogTitleByID
	EpisodeID domain.EpisodeID `path:"episodeId"`
	Monitored bool             `json:"monitored,omitzero"`
}

type SetScopeMonitoredRequest struct {
	Scope     domain.StorageScope `json:"scope"`
	Monitored bool                `json:"monitored,omitzero"`
}

type EpisodeGroupResponse struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Type         EpisodeGroupType `json:"type"`
	EpisodeCount int              `json:"episodeCount"`
	GroupCount   int              `json:"groupCount"`
}

type SelectEpisodeGroupRequest struct {
	CatalogTitleByID
	// GroupID is a TMDB episode group of this series, or "" for aired order.
	GroupID string `json:"groupId,omitzero"`
}

type UpdateTitleRequest struct {
	CatalogTitleByID
	ProfileID            *domain.ProfileID `json:"profileId,omitzero"`
	Monitored            *bool             `json:"monitored,omitzero"`
	MonitorFutureSeasons *bool             `json:"monitorFutureSeasons,omitzero"`
	AllowUpgrades        *bool             `json:"allowUpgrades,omitzero"`
}

type RefreshTitleResponse struct {
	Queued bool `json:"queued"`
}

type RemoveTitleResponse struct {
	ID domain.TitleID `json:"id"`
}

type DiscoverItemResponse struct {
	TmdbID    domain.TmdbID    `json:"tmdbId"`
	Kind      domain.MediaKind `json:"kind"`
	Name      string           `json:"name"`
	Year      int              `json:"year"`
	Overview  string           `json:"overview"`
	PosterURL *string          `json:"posterUrl"`
	InLibrary bool             `json:"inLibrary"`
	// TitleID is set when InLibrary.
	TitleID *domain.TitleID `json:"titleId"`
}

type DiscoverSeasonResponse struct {
	Number       int  `json:"number"`
	EpisodeCount int  `json:"episodeCount"`
	Monitored    bool `json:"monitored"`
}

type DiscoverDetailResponse struct {
	DiscoverItemResponse
	// Seasons is empty for movies.
	Seasons []DiscoverSeasonResponse `json:"seasons"`
}

type DiscoverResponse struct {
	// Trending is true when the query was empty and the items are TMDB's trending titles this week.
	Trending bool                   `json:"trending"`
	Items    []DiscoverItemResponse `json:"items"`
}

type CatalogSettingsResponse struct {
	Language      string `json:"language"`
	ReleaseRegion string `json:"releaseRegion"`
}

type UpdateCatalogSettingsRequest struct {
	Language      string `json:"language"`
	ReleaseRegion string `json:"releaseRegion"`
}

type AttributionResponse struct {
	Notice string `json:"notice"`
	// LogoURL is a data URI of TMDB's logo.
	LogoURL string `json:"logoUrl"`
	Link    string `json:"link"`
}

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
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

func (c *Controller) listTitles(ctx context.Context, in ListTitlesRequest) ([]TitleResponse, error) {
	views, err := c.service.Titles(ctx, TitleQuery{
		Filter: api.TitleFilter{Kind: in.Kind, Monitored: in.Monitored, Released: in.Released, IDs: in.IDs},
		Search: in.Search, Sort: in.Sort,
	})
	response := make([]TitleResponse, 0, len(views))
	for _, v := range views {
		response = append(response, titleResponse(v))
	}
	return response, err
}

func (c *Controller) getTitle(ctx context.Context, in CatalogTitleByID) (TitleResponse, error) {
	view, err := c.service.Title(ctx, in.ID)
	return titleResponse(view), err
}

func (c *Controller) updateTitle(ctx context.Context, in UpdateTitleRequest) (TitleResponse, error) {
	view, err := c.service.UpdateTitle(ctx, in.ID, TitleUpdate{
		Profile: in.ProfileID, Monitored: in.Monitored,
		MonitorFutureSeasons: in.MonitorFutureSeasons, AllowUpgrades: in.AllowUpgrades,
	})
	return titleResponse(view), err
}

func (c *Controller) refreshTitle(ctx context.Context, in CatalogTitleByID) (RefreshTitleResponse, error) {
	return RefreshTitleResponse{Queued: true}, c.service.QueueRefresh(ctx, in.ID)
}

func (c *Controller) updateSeason(ctx context.Context, in UpdateSeasonRequest) (TitleResponse, error) {
	view, err := c.service.SetSeasonMonitored(ctx, in.ID, in.Season, in.Monitored)
	return titleResponse(view), err
}

func (c *Controller) setScopeMonitored(ctx context.Context, in SetScopeMonitoredRequest) (TitleResponse, error) {
	view, err := c.service.SetScopeMonitored(ctx, in.Scope, in.Monitored)
	return titleResponse(view), err
}

func (c *Controller) updateEpisode(ctx context.Context, in UpdateEpisodeRequest) (TitleResponse, error) {
	view, err := c.service.SetEpisodeMonitored(ctx, in.ID, in.EpisodeID, in.Monitored)
	return titleResponse(view), err
}

func (c *Controller) listEpisodeGroups(ctx context.Context, in CatalogTitleByID) ([]EpisodeGroupResponse, error) {
	groups, err := c.service.EpisodeGroups(ctx, in.ID)
	response := make([]EpisodeGroupResponse, 0, len(groups))
	for _, g := range groups {
		kind, ok := episodeGroupTypes[g.Type]
		if !ok {
			kind = EpisodeGroupTypeUnknown
		}
		response = append(response, EpisodeGroupResponse{ID: g.ID, Name: g.Name, Type: kind, EpisodeCount: g.EpisodeCount, GroupCount: g.GroupCount})
	}
	return response, err
}

func (c *Controller) selectEpisodeGroup(ctx context.Context, in SelectEpisodeGroupRequest) (TitleResponse, error) {
	view, err := c.service.SelectEpisodeGroup(ctx, in.ID, in.GroupID)
	return titleResponse(view), err
}

func (c *Controller) updateTitleLanguages(ctx context.Context, in UpdateTitleLanguagesRequest) (TitleResponse, error) {
	var override []api.WantedLanguage
	if in.Languages != nil {
		override = wantedLanguages(*in.Languages)
	}
	view, err := c.service.SetTitleLanguages(ctx, in.ID, override)
	return titleResponse(view), err
}

func (c *Controller) getLanguages(ctx context.Context, _ gusset.None) (WantedLanguagesResponse, error) {
	langs, err := c.service.GlobalLanguages(ctx)
	return languagesResponse(langs), err
}

func (c *Controller) updateLanguages(ctx context.Context, in UpdateWantedLanguagesRequest) (WantedLanguagesResponse, error) {
	langs, err := c.service.SetGlobalLanguages(ctx, wantedLanguages(in.Languages))
	return languagesResponse(langs), err
}

func wantedLanguages(entries []WantedLanguageEntry) []api.WantedLanguage {
	langs := make([]api.WantedLanguage, 0, len(entries))
	for _, e := range entries {
		langs = append(langs, api.WantedLanguage(e))
	}
	return langs
}

func languageEntries(langs []api.WantedLanguage) []WantedLanguageEntry {
	entries := make([]WantedLanguageEntry, 0, len(langs))
	for _, l := range langs {
		entries = append(entries, WantedLanguageEntry(l))
	}
	return entries
}

func languagesResponse(langs []api.WantedLanguage) WantedLanguagesResponse {
	response := WantedLanguagesResponse{Languages: languageEntries(langs), Available: make([]LanguageOptionResponse, 0, len(LanguageOptions))}
	for _, option := range LanguageOptions {
		response.Available = append(response.Available, LanguageOptionResponse(option))
	}
	return response
}

func (c *Controller) removeTitle(ctx context.Context, in CatalogTitleByID) (RemoveTitleResponse, error) {
	return RemoveTitleResponse(in), c.service.RemoveTitle(ctx, in.ID)
}

// image lets a browser keep an image for a day, because a page can show thousands of posters. After that, the
// browser asks with the ETag.
func (c *Controller) image(ctx context.Context, in TitleImageRequest) (web.Response[web.File], error) {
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

func (c *Controller) discover(ctx context.Context, in DiscoverRequest) (DiscoverResponse, error) {
	items, err := c.service.Discover(ctx, in.Search)
	response := DiscoverResponse{Trending: strings.TrimSpace(in.Search) == "", Items: make([]DiscoverItemResponse, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, discoverItemResponse(item))
	}
	return response, err
}

func discoverItemResponse(item DiscoverItem) DiscoverItemResponse {
	entry := DiscoverItemResponse{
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

func (c *Controller) discoverDetail(ctx context.Context, in DiscoverDetailRequest) (DiscoverDetailResponse, error) {
	detail, err := c.service.DiscoverDetail(ctx, in.Kind, in.TmdbID)
	response := DiscoverDetailResponse{DiscoverItemResponse: discoverItemResponse(detail.DiscoverItem), Seasons: make([]DiscoverSeasonResponse, 0, len(detail.Seasons))}
	if detail.View != nil {
		response.PosterURL = titleResponse(*detail.View).Images.Poster
	}
	for _, season := range detail.Seasons {
		response.Seasons = append(response.Seasons, DiscoverSeasonResponse{Number: season.Number, EpisodeCount: season.Episodes, Monitored: season.Monitored})
	}
	return response, err
}

func (c *Controller) getSettings(ctx context.Context, _ gusset.None) (CatalogSettingsResponse, error) {
	m, err := c.service.Settings(ctx)
	return CatalogSettingsResponse(m), err
}

func (c *Controller) updateSettings(ctx context.Context, in UpdateCatalogSettingsRequest) (CatalogSettingsResponse, error) {
	m, err := c.service.UpdateSettings(ctx, MetadataSettings(in))
	return CatalogSettingsResponse(m), err
}

func (c *Controller) attribution(context.Context, gusset.None) (AttributionResponse, error) {
	return AttributionResponse{
		Notice:  attributionNotice,
		LogoURL: svgDataURIPrefix + base64.StdEncoding.EncodeToString(tmdbLogo),
		Link:    attributionLink,
	}, nil
}

func titleResponse(v TitleView) TitleResponse {
	r := TitleResponse{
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
		ReleaseDates:         ReleaseDatesResponse(v.Dates),
		Origin:               v.Origin,
		RequestedBy:          v.RequestedBy,
		AddedAt:              v.AddedAt,
		EpisodeGroupID:       v.EpisodeGroupID,
		Seasons:              make([]SeasonResponse, 0, len(v.Seasons)),
	}
	if v.LanguagesOverride != nil {
		r.LanguagesOverride = ptr(languageEntries(v.LanguagesOverride))
	}
	for _, kind := range v.Images {
		url := imagesPath + string(v.ID) + "/" + kind
		switch kind {
		case api.ImageKindPoster:
			r.Images.Poster = &url
		case api.ImageKindBackdrop:
			r.Images.Backdrop = &url
		case api.ImageKindLogo:
			r.Images.Logo = &url
		}
	}
	if v.Series != nil {
		r.SeasonCount, r.WantedEpisodeCount = v.Series.Seasons, v.Series.WantedEpisodes
		if next := v.Series.Next; next != nil && next.AirDate != nil {
			r.NextEpisode = &NextEpisodeResponse{Season: next.Season, Number: next.Number, AirDate: *next.AirDate}
		}
	}
	for _, s := range v.Seasons {
		season := SeasonResponse{Number: s.Number, Monitored: s.Monitored, Episodes: make([]EpisodeResponse, 0, len(s.Episodes))}
		for _, e := range s.Episodes {
			season.Episodes = append(season.Episodes, EpisodeResponse{
				ID: e.ID, Season: e.Season, Number: e.Number, AiredSeason: e.AiredSeason, AiredNumber: e.AiredNumber,
				Name: e.Name, AirDate: e.AirDate, RuntimeMinutes: e.RuntimeMinutes, Monitored: e.Monitored, Released: e.Released,
			})
		}
		r.Seasons = append(r.Seasons, season)
	}
	return r
}
