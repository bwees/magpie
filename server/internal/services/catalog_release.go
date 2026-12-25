package services

import (
	"slices"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
)

// theatricalHoldback is how long after the theatrical date a movie with no digital or physical date
// counts as released.
const (
	theatricalHoldback = 90 * 24 * time.Hour
	anyRegion          = ""
)

var (
	homeReleaseTypes = []clients.TmdbReleaseType{clients.TmdbReleaseDigital, clients.TmdbReleasePhysical}
	theatricalTypes  = []clients.TmdbReleaseType{clients.TmdbReleaseTheatricalLimited, clients.TmdbReleaseTheatrical}
	digitalTypes     = []clients.TmdbReleaseType{clients.TmdbReleaseDigital}
	physicalTypes    = []clients.TmdbReleaseType{clients.TmdbReleasePhysical}
)

// resolveReleaseDates picks the earliest date per kind. Digital and physical come from the region when it
// has either of them, else from any region, so they follow the released rule. Theatrical comes from the
// region when it has one, else from any region.
func resolveReleaseDates(dates []clients.TmdbReleaseDate, region string) domain.ReleaseDates {
	homeRegion := anyRegion
	if earliest(dates, region, homeReleaseTypes) != nil {
		homeRegion = region
	}
	theatricalRegion := anyRegion
	if earliest(dates, region, theatricalTypes) != nil {
		theatricalRegion = region
	}
	return domain.ReleaseDates{
		Theatrical: earliest(dates, theatricalRegion, theatricalTypes),
		Digital:    earliest(dates, homeRegion, digitalTypes),
		Physical:   earliest(dates, homeRegion, physicalTypes),
	}
}

// releasePoint is when a movie counts as released: its earliest digital or physical date, else its
// theatrical date plus the holdback. Nil means never.
func releasePoint(d domain.ReleaseDates) *time.Time {
	if home := earliestOf(d.Digital, d.Physical); home != nil {
		return home
	}
	if d.Theatrical != nil {
		point := d.Theatrical.Add(theatricalHoldback)
		return &point
	}
	return nil
}

// releasedBy reports whether the release point has been reached at now.
func releasedBy(d domain.ReleaseDates, now time.Time) bool {
	point := releasePoint(d)
	return point != nil && !now.Before(*point)
}

func earliest(dates []clients.TmdbReleaseDate, region string, types []clients.TmdbReleaseType) *time.Time {
	var found *time.Time
	for _, d := range dates {
		if (region != anyRegion && d.Region != region) || !slices.Contains(types, d.Type) {
			continue
		}
		if found == nil || d.Date.Before(*found) {
			found = Ptr(d.Date.UTC())
		}
	}
	return found
}

func earliestOf(times ...*time.Time) *time.Time {
	var found *time.Time
	for _, t := range times {
		if t != nil && (found == nil || t.Before(*found)) {
			found = t
		}
	}
	return found
}

func Ptr[T any](v T) *T {
	return &v
}
