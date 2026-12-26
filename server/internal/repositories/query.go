// Package repositories reads and writes the tables of the database, and the image files.
package repositories

import (
	"errors"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

const ignoreCase = "NOCASE"

// one gives the value of what a query found, or apperr.ErrNotFound.
func one[T any](found *T, err error) (value T, _ error) {
	if errors.Is(err, ant.ErrNotFound) {
		return value, apperr.ErrNotFound
	}
	if err != nil {
		return value, err
	}
	return *found, nil
}

// all gives the values of what a query found.
func all[T any](found []*T, err error) ([]T, error) {
	values := make([]T, len(found))
	for i, value := range found {
		values[i] = *value
	}
	return values, err
}

// only gives the error of a write whose result does not matter.
func only[T any](_ T, err error) error { return err }
