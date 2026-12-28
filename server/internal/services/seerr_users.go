package services

import (
	"context"
	"slices"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
)

// PrincipalOf finds the user that an API key acts for, by their number. A number of two users finds nobody, because the
// key must not get the rights of the wrong one.
func (s *SeerrService) PrincipalOf(ctx context.Context, number int64) (domain.Principal, error) {
	rows, err := s.users.AllRows(ctx)
	if err != nil {
		return domain.Principal{}, err
	}
	rows = slices.DeleteFunc(rows, func(row models.UserRow) bool { return seerrNumber(row.ID) != number })
	if len(rows) != 1 || rows[0].Disabled {
		return domain.Principal{}, ErrSignedOut
	}
	return rows[0].User().Principal(), nil
}

func (s *SeerrService) UserByJellyfinID(ctx context.Context, id string) (dtos.SeerrUser, error) {
	row, err := s.users.UserByJellyfinID(ctx, id)
	return SeerrViewer{User: row.User()}.Profile(), err
}

func (s *SeerrService) JellyfinSettings(ctx context.Context) (dtos.SeerrJellyfinSettings, error) {
	id, err := s.jellyfin.ServerID(ctx)
	return dtos.SeerrJellyfinSettings{ServerID: id}, err
}
