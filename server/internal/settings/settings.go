// Package settings stores typed values in platform_settings under owner-prefixed keys.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/owner"

	"github.com/skudra-go/ant"
)

const keySeparator = "."

var ErrUnknownOwner = errors.New("settings: key owner is not the platform or a context")

type Store struct {
	db *database.DB
}

func NewStore(d *database.DB) *Store {
	return &Store{db: d}
}

// Key is one setting. Unset keys read as Default.
type Key[T any] struct {
	Owner   owner.Name
	Name    string
	Default T
}

// NewKey names a setting "<owner>.<name>".
func NewKey[T any](o owner.Name, name string, def T) Key[T] {
	return Key[T]{Owner: o, Name: name, Default: def}
}

func (k Key[T]) String() string {
	return string(k.Owner) + keySeparator + k.Name
}

// Get reads the setting, in the transaction of ctx if there is one.
func (k Key[T]) Get(ctx context.Context, s *Store) (T, error) {
	if !k.Owner.Known() {
		return k.Default, fmt.Errorf("%w: %q", ErrUnknownOwner, k)
	}
	stored, err := s.read(ctx, k.String())
	if errors.Is(err, ant.ErrNotFound) {
		return k.Default, nil
	}
	if err != nil {
		return k.Default, err
	}
	var value T
	if err := json.Unmarshal([]byte(stored), &value); err != nil {
		return k.Default, fmt.Errorf("decoding setting %s: %w", k, err)
	}
	return value, nil
}

// Set writes the setting. In a transaction, the setting changes together with the other state.
func (k Key[T]) Set(ctx context.Context, s *Store, value T) error {
	if !k.Owner.Known() {
		return fmt.Errorf("%w: %q", ErrUnknownOwner, k)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encoding setting %s: %w", k, err)
	}
	return s.write(ctx, k.String(), string(encoded))
}

// read and write are not generic, because each package that uses a Key would compile the queries of ant again.
func (s *Store) read(ctx context.Context, key string) (string, error) {
	row, err := database.Tables(ctx, s.db).Settings.Find(ctx, key)
	if err != nil {
		return "", err
	}
	return row.Value, nil
}

func (s *Store) write(ctx context.Context, key, value string) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row := models.SettingRow{Key: key, Value: value, UpdatedAt: time.Now()}
		_, err := database.Tables(ctx, s.db).Settings.Upsert(ctx, &row, ant.OnConflict(&models.Settings.Key))
		return err
	})
}

// Every is the time of a schedule that repeats after the interval in key. Zero pauses it.
func Every(s *Store, key Key[Duration]) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		interval, err := key.Get(ctx, s)
		if err != nil || interval <= 0 {
			return "", err
		}
		return "@every " + interval.Std().String(), nil
	}
}
