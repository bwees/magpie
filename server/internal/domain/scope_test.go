package domain

import (
	"errors"
	"testing"
)

func TestStorageScopeValidate(t *testing.T) {
	title := NewID[TitleID]()
	cases := []struct {
		name  string
		scope StorageScope
		kind  MediaKind
		want  error
	}{
		{"a movie is always whole", StorageScope{Title: title}, MediaKindMovie, nil},
		{"a movie has no seasons", StorageScope{Title: title, Seasons: []int{1}}, MediaKindMovie, ErrInvalidScope},
		{"seasons of a series", StorageScope{Title: title, Seasons: []int{1, 2}}, MediaKindSeries, nil},
		{"the whole series", StorageScope{Title: title, WholeSeries: true}, MediaKindSeries, nil},
		{"an empty series scope", StorageScope{Title: title}, MediaKindSeries, ErrInvalidScope},
		{"seasons and the whole series", StorageScope{Title: title, Seasons: []int{1}, WholeSeries: true}, MediaKindSeries, ErrInvalidScope},
		{"a negative season", StorageScope{Title: title, Seasons: []int{-1}}, MediaKindSeries, ErrInvalidScope},
		{"no title", StorageScope{WholeSeries: true}, MediaKindSeries, ErrInvalidScope},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.scope.Validate(c.kind); !errors.Is(got, c.want) {
				t.Errorf("Validate = %v, want %v", got, c.want)
			}
		})
	}
}

func TestStorageScopeWhole(t *testing.T) {
	title := NewID[TitleID]()
	if !(StorageScope{Title: title}).Whole() {
		t.Error("a movie scope is not whole")
	}
	if !(StorageScope{Title: title, WholeSeries: true}).Whole() {
		t.Error("a whole-series scope is not whole")
	}
	if (StorageScope{Title: title, Seasons: []int{1}}).Whole() {
		t.Error("a season scope is whole")
	}
}
