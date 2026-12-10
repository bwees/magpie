package domain

import (
	"errors"
	"fmt"
)

// ErrInvalidScope: a StorageScope names no title, or no part of a series.
var ErrInvalidScope = errors.New("invalid storage scope")

// StorageScope is the part of a Title that a storage action changes: a movie, some seasons of a series,
// or the whole series. A whole series also covers the seasons that it gets later.
type StorageScope struct {
	Title TitleID `json:"titleId" validate:"required"`
	// Seasons are season numbers in the current numbering. A movie has none.
	Seasons []int `json:"seasons"`
	// WholeSeries is an explicit choice, so a scope with no seasons never widens to the series.
	WholeSeries bool `json:"wholeSeries"`
}

// Validate rejects a scope with no title, a series scope with neither seasons nor WholeSeries (or both),
// and a movie scope with seasons.
func (s StorageScope) Validate(kind MediaKind) error {
	if s.Title == "" {
		return fmt.Errorf("%w: no title", ErrInvalidScope)
	}
	for _, season := range s.Seasons {
		if season < 0 {
			return fmt.Errorf("%w: season %d", ErrInvalidScope, season)
		}
	}
	if kind != MediaKindSeries {
		if len(s.Seasons) > 0 || s.WholeSeries {
			return fmt.Errorf("%w: a movie has no seasons", ErrInvalidScope)
		}
		return nil
	}
	if s.WholeSeries == (len(s.Seasons) > 0) {
		return fmt.Errorf("%w: give either seasons or the whole series", ErrInvalidScope)
	}
	return nil
}

// Whole says the scope covers the whole Title. Call it only on a valid scope.
func (s StorageScope) Whole() bool {
	return s.WholeSeries || len(s.Seasons) == 0
}
