package services

import (
	"context"
	"crypto/rand"
	"errors"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/secret"
)

var (
	ErrNoSuchAPIKey = apperr.NotFound("no such API key")
	errWrongAPIKey  = apperr.Unauthorized("this API key does not exist")
)

func (s *IdentityService) APIKeys(ctx context.Context) ([]domain.APIKey, error) {
	rows, err := s.users.APIKeys(ctx)
	keys := make([]domain.APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, row.Key())
	}
	return keys, err
}

// CreateAPIKey returns the text of the key, which nobody can read again.
func (s *IdentityService) CreateAPIKey(ctx context.Context, principal domain.Principal, name string) (domain.APIKey, gusset.Secret, error) {
	token := rand.Text()
	row := models.APIKeyRow{
		ID: domain.NewID[domain.APIKeyID](), UserID: principal.User, Name: name, TokenHash: secret.HashToken(token), CreatedAt: s.clock.Now(),
	}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		owner, err := s.users.UserRow(ctx, principal.User)
		if err != nil {
			return err
		}
		row.User = &owner
		return s.users.InsertAPIKey(ctx, row)
	})
	if err != nil {
		return domain.APIKey{}, "", err
	}
	return row.Key(), gusset.Secret(token), nil
}

// DeleteAPIKey also closes the live connections of the owner, because one of them can use the key.
func (s *IdentityService) DeleteAPIKey(ctx context.Context, id domain.APIKeyID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		key, err := s.users.APIKey(ctx, id)
		if errors.Is(err, apperr.ErrNotFound) {
			return ErrNoSuchAPIKey
		}
		if err != nil {
			return err
		}
		if err := s.users.DeleteAPIKey(ctx, id); err != nil {
			return err
		}
		return s.events.Publish(ctx, events.AccessChanged{User: key.UserID})
	})
}

// AuthenticateKey returns the owner of an API key.
func (s *IdentityService) AuthenticateKey(ctx context.Context, key string) (domain.Principal, error) {
	found, err := s.users.APIKeyByHash(ctx, secret.HashToken(key))
	if errors.Is(err, apperr.ErrNotFound) {
		return domain.Principal{}, errWrongAPIKey
	}
	if err != nil {
		return domain.Principal{}, err
	}
	if found.User.Disabled {
		return domain.Principal{}, ErrSignedOut
	}
	return found.User.User().Principal(), nil
}
