package dtos

import (
	"time"

	"magpie/internal/domain"
)

type ListTitlesRequest struct {
	Search    string            `query:"q" doc:"Match the name, original name or an alias"`
	Kind      *domain.MediaKind `query:"kind"`
	Monitored *bool             `query:"monitored" doc:"Only monitored (true) or unmonitored (false) Titles"`
	Released  *bool             `query:"released" doc:"Only released (true) or unreleased (false) Titles"`
	IDs       []domain.TitleID  `query:"ids" maxItems:"500" doc:"Only these Titles"`
	Sort      domain.TitleSort  `query:"sort" default:"NAME" doc:"NAME, ADDED (newest first), YEAR (newest first) or NEXT_AIRING (soonest next episode first)"`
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
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	Type         domain.EpisodeGroupType `json:"type"`
	EpisodeCount int                     `json:"episodeCount"`
	GroupCount   int                     `json:"groupCount"`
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
