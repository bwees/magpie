package domain

import (
	"time"

	"github.com/bwees/gusset/apperr"
)

// Title.SeriesStatus values; movies have "".
const (
	SeriesStatusContinuing = "CONTINUING"
	SeriesStatusEnded      = "ENDED"
)

// ImagePath kinds.
const (
	ImageKindPoster   = "POSTER"
	ImageKindBackdrop = "BACKDROP"
	ImageKindLogo     = "LOGO"
)

type Title struct {
	ID       TitleID
	Kind     MediaKind
	External ExternalIDs // Tmdb always set; Tvdb/Imdb may be nil
	Name     string
	// OriginalName is the title in its original language.
	OriginalName string
	// Aliases are alternative titles from TMDB, for release matching.
	Aliases []string
	Year    int
	// RuntimeMinutes is the movie runtime, or the typical episode runtime; 0 if unknown.
	RuntimeMinutes       int
	OriginalLanguage     Language
	SeriesStatus         string // SeriesStatusContinuing | SeriesStatusEnded; "" for movies
	Profile              ProfileID
	Monitored            bool
	MonitorFutureSeasons bool
	// AllowUpgrades keeps upgrading this title while upgrades are turned off for the instance.
	AllowUpgrades  bool
	EpisodeGroupID string // "" = TMDB aired order
	Dates          ReleaseDates
	// Released follows the global "released" rule for movies; for series, any episode is released.
	Released    bool
	ReleasedAt  *time.Time
	Origin      Origin // REQUEST | MANUAL | LIBRARY_SCAN | MIGRATION
	RequestedBy *UserID
}

// ReleaseDates are the earliest dates in the release region, else in any region.
type ReleaseDates struct {
	Theatrical, Digital, Physical *time.Time
}

type WantedLanguage struct {
	Language Language `json:"language"`
	// Forced also wants a forced track.
	Forced bool `json:"forced"`
	// HearingImpaired accepts the HI variant.
	HearingImpaired bool `json:"hearingImpaired"`
}

type Episode struct {
	ID    EpisodeID
	Title TitleID
	// Season and Number are in the current numbering (the episode group if one is set).
	Season, Number int
	// AiredSeason and AiredNumber are TMDB aired order, for release-name matching.
	AiredSeason, AiredNumber int
	Name                     string
	AirDate                  *time.Time
	RuntimeMinutes           int
	Monitored                bool
	Released                 bool
}

// TitleFilter fields that are nil or empty don't filter.
type TitleFilter struct {
	Kind      *MediaKind
	Monitored *bool
	Released  *bool
	IDs       []TitleID
}

// WantedScope selects one Title for WantedEpisodeIDs.
type WantedScope struct {
	Title TitleID
	// Seasons keeps the episodes of these seasons, in the current numbering. Empty keeps every season.
	Seasons []int
}

// WantedScopesOf selects every season of each title.
func WantedScopesOf(titles []TitleID) []WantedScope {
	scopes := make([]WantedScope, 0, len(titles))
	for _, title := range titles {
		scopes = append(scopes, WantedScope{Title: title})
	}
	return scopes
}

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

// TitleSort orders title lists.
type TitleSort string

const (
	TitleSortName  TitleSort = "NAME"
	TitleSortAdded TitleSort = "ADDED"
	TitleSortYear  TitleSort = "YEAR"
	// TitleSortNextAiring: the soonest next episode first; titles without one follow by name.
	TitleSortNextAiring TitleSort = "NEXT_AIRING"
)

func (TitleSort) Values() []TitleSort {
	return []TitleSort{TitleSortName, TitleSortAdded, TitleSortYear, TitleSortNextAiring}
}

func UTC(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

var (
	ErrTitleNotFound = apperr.New(apperr.KindNotFound, "title_not_found", "no such title")
	ErrImageNotFound = apperr.New(apperr.KindNotFound, "image_not_found", "no such image in the cache")
)
