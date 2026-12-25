package domain

import (
	"github.com/bwees/gusset/apperr"
)

// ErrInvalidScope: a StorageScope names no title, or no part of a series.
var ErrInvalidScope = apperr.New(apperr.KindInvalid, "invalid_scope", "the storage scope is not valid")

// StorageScope is the part of a Title that a storage action changes: a movie, some seasons of a series,
// or the whole series. A whole series also covers the seasons that it gets later.
type StorageScope struct {
	Title TitleID `json:"titleId"`
	// Seasons are season numbers in the current numbering. A movie has none.
	Seasons []int `json:"seasons,omitzero"`
	// WholeSeries is an explicit choice, so a scope with no seasons never widens to the series.
	WholeSeries bool `json:"wholeSeries,omitzero"`
}

// Validate rejects a scope with no title, a series scope with neither seasons nor WholeSeries (or both),
// and a movie scope with seasons.
func (s StorageScope) Validate(kind MediaKind) error {
	if s.Title == "" {
		return ErrInvalidScope.With("the scope has no title")
	}
	for _, season := range s.Seasons {
		if season < 0 {
			return ErrInvalidScope.With("season %d is not a season number", season)
		}
	}
	if kind != MediaKindSeries {
		if len(s.Seasons) > 0 || s.WholeSeries {
			return ErrInvalidScope.With("a movie has no seasons")
		}
		return nil
	}
	if s.WholeSeries == (len(s.Seasons) > 0) {
		return ErrInvalidScope.With("give either seasons or the whole series")
	}
	return nil
}

// Whole says the scope covers the whole Title. Call it only on a valid scope.
func (s StorageScope) Whole() bool {
	return s.WholeSeries || len(s.Seasons) == 0
}
