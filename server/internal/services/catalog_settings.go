package services

import (
	"regexp"
	"time"

	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

const (
	DefaultMetadataLanguage = "en-US"
	DefaultReleaseRegion    = "US"

	defaultMovieRefresh            = 7 * 24 * time.Hour
	defaultContinuingSeriesRefresh = 24 * time.Hour
	defaultEndedSeriesRefresh      = 7 * 24 * time.Hour
	defaultReleaseClock            = time.Hour
)

var ErrInvalidCatalogSettings = apperr.New(apperr.KindInvalid, "invalid_catalog_settings", "the catalog settings are not valid")

// MetadataSettings are the TMDB language for names and overviews, and the region whose release dates count.
type MetadataSettings struct {
	Language      string `json:"language"`
	ReleaseRegion string `json:"releaseRegion"`
}

var (
	// languageTag is TMDB's language form: ISO 639-1, optionally with an ISO 3166-1 region ("en", "pt-BR").
	languageTag = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
	// regionCode is ISO 3166-1 alpha-2.
	regionCode = regexp.MustCompile(`^[A-Z]{2}$`)
)

func (m MetadataSettings) Validate() error {
	if !languageTag.MatchString(m.Language) {
		return ErrInvalidCatalogSettings.With("language %q is not like en or en-US", m.Language)
	}
	if !regionCode.MatchString(m.ReleaseRegion) {
		return ErrInvalidCatalogSettings.With("release region %q is not a two-letter country code", m.ReleaseRegion)
	}
	return nil
}

var (
	metadataSetting = settings.NewKey(owner.Catalog, "metadata", MetadataSettings{
		Language:      DefaultMetadataLanguage,
		ReleaseRegion: DefaultReleaseRegion,
	})
	movieRefreshInterval            = settings.NewKey(owner.Catalog, "schedule.movieRefresh", settings.Duration(defaultMovieRefresh))
	continuingSeriesRefreshInterval = settings.NewKey(owner.Catalog, "schedule.continuingSeriesRefresh", settings.Duration(defaultContinuingSeriesRefresh))
	endedSeriesRefreshInterval      = settings.NewKey(owner.Catalog, "schedule.endedSeriesRefresh", settings.Duration(defaultEndedSeriesRefresh))
	releaseClockInterval            = settings.NewKey(owner.Catalog, "schedule.releaseClock", settings.Duration(defaultReleaseClock))
	// RefreshPaused is set when TMDB rejects the key and cleared when the TMDB connection is healthy again.
	RefreshPaused = settings.NewKey(owner.Catalog, "refresh.paused", false)
)
