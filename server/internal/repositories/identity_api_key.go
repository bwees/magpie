package repositories

import (
	"context"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

func (r *UserRepository) InsertAPIKey(ctx context.Context, row models.APIKeyRow) error {
	return database.Tables(ctx, r.db).APIKeys.InsertOnly(ctx, &row)
}

func (r *UserRepository) APIKeys(ctx context.Context) ([]models.APIKeyRow, error) {
	return all(database.Tables(ctx, r.db).APIKeys.IncludeJoined(&models.APIKeys.User).OrderBy(&models.APIKeys.Name).ThenBy(&models.APIKeys.ID).All(ctx))
}

func (r *UserRepository) APIKey(ctx context.Context, id domain.APIKeyID) (models.APIKeyRow, error) {
	return one(database.Tables(ctx, r.db).APIKeys.Find(ctx, id))
}

func (r *UserRepository) APIKeyByHash(ctx context.Context, hash string) (models.APIKeyRow, error) {
	return one(database.Tables(ctx, r.db).APIKeys.Where(ant.Eq(&models.APIKeys.TokenHash, hash)).IncludeJoined(&models.APIKeys.User).First(ctx))
}

func (r *UserRepository) DeleteAPIKey(ctx context.Context, id domain.APIKeyID) error {
	return only(database.Tables(ctx, r.db).APIKeys.Where(ant.Eq(&models.APIKeys.ID, id)).Delete(ctx))
}
