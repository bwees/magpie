package repositories

import (
	"context"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

// RowFromUser stores u's Permissions as its toggles.
func RowFromUser(u domain.User) models.UserRow {
	return models.UserRow{
		ID:                 u.ID,
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		Role:               u.Role,
		JellyfinUserID:     u.JellyfinUserID,
		IsLocalAdmin:       u.LocalAdmin,
		AutoApproveMovies:  u.Permissions.AutoApproveMovies,
		AutoApproveTV:      u.Permissions.AutoApproveTV,
		ViewOthersRequests: u.Permissions.ViewOthersRequests,
		ReportIssues:       u.Permissions.ReportIssues,
		ManageFiles:        u.Permissions.ManageFiles,
		OnlyOwnTitles:      u.OnlyOwnTitles,
		Disabled:           u.Disabled,
	}
}

// UserRepository stores users and sessions.
type UserRepository struct {
	db *database.DB
}

func NewUserRepository(d *database.DB) *UserRepository {
	return &UserRepository{db: d}
}

func (r *UserRepository) User(ctx context.Context, id domain.UserID) (domain.User, error) {
	row, err := r.UserRow(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	return row.User(), nil
}

func (r *UserRepository) Users(ctx context.Context, ids []domain.UserID) ([]domain.User, error) {
	rows, err := database.Tables(ctx, r.db).Users.Where(ant.In(&models.Users.ID, ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	found := make(map[domain.UserID]domain.User, len(rows))
	for _, row := range rows {
		found[row.ID] = row.User()
	}
	users := make([]domain.User, 0, len(rows))
	for _, id := range ids {
		if u, ok := found[id]; ok {
			users = append(users, u)
		}
	}
	return users, nil
}

var enabledAdmin = []ant.Cond{ant.Eq(&models.Users.Role, domain.RoleAdmin), ant.Eq(&models.Users.Disabled, false)}

func (r *UserRepository) Admins(ctx context.Context) ([]domain.User, error) {
	rows, err := database.Tables(ctx, r.db).Users.Where(enabledAdmin...).OrderBy(&models.Users.Username).All(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, row.User())
	}
	return users, nil
}

func (r *UserRepository) AdminExists(ctx context.Context) (bool, error) {
	return database.Tables(ctx, r.db).Users.Where(ant.Eq(&models.Users.Role, domain.RoleAdmin)).Exists(ctx)
}

// LocalAdminByUsername matches case-insensitively, as the username column does.
func (r *UserRepository) LocalAdminByUsername(ctx context.Context, username string) (models.UserRow, error) {
	return one(database.Tables(ctx, r.db).Users.Where(ant.Eq(&models.Users.IsLocalAdmin, true), ant.Eq(&models.Users.Username, username)).First(ctx))
}

func (r *UserRepository) UserRow(ctx context.Context, id domain.UserID) (models.UserRow, error) {
	return one(database.Tables(ctx, r.db).Users.Find(ctx, id))
}

func (r *UserRepository) InsertUser(ctx context.Context, row models.UserRow) error {
	return database.Tables(ctx, r.db).Users.Insert(ctx, &row)
}

func (r *UserRepository) SetPasswordHash(ctx context.Context, id domain.UserID, hash string) error {
	return r.update(ctx, id, ant.Set(&models.Users.PasswordHash, &hash))
}

func (r *UserRepository) SetLastLogin(ctx context.Context, id domain.UserID, at time.Time) error {
	return r.update(ctx, id, ant.Set(&models.Users.LastLoginAt, &at))
}

func (r *UserRepository) UserByJellyfinID(ctx context.Context, jellyfinID string) (models.UserRow, error) {
	return one(database.Tables(ctx, r.db).Users.Where(ant.Eq(&models.Users.JellyfinUserID, &jellyfinID)).First(ctx))
}

// UsernameTaken matches case-insensitively, as the username column does.
func (r *UserRepository) UsernameTaken(ctx context.Context, username string) (bool, error) {
	return database.Tables(ctx, r.db).Users.Where(ant.Eq(&models.Users.Username, username)).Exists(ctx)
}

func (r *UserRepository) AllRows(ctx context.Context) ([]models.UserRow, error) {
	return all(database.Tables(ctx, r.db).Users.OrderBy(&models.Users.Username).All(ctx))
}

func (r *UserRepository) EnabledAdminCount(ctx context.Context) (int64, error) {
	return database.Tables(ctx, r.db).Users.Where(enabledAdmin...).Count(ctx)
}

func (r *UserRepository) RecordLogin(ctx context.Context, id domain.UserID, displayName string, at time.Time) error {
	return r.update(ctx, id, ant.Set(&models.Users.DisplayName, displayName), ant.Set(&models.Users.LastLoginAt, &at))
}

// SaveAccess writes the role, permission toggles and disabled flag of row.
func (r *UserRepository) SaveAccess(ctx context.Context, row models.UserRow) error {
	return r.update(ctx, row.ID,
		ant.Set(&models.Users.Role, row.Role),
		ant.Set(&models.Users.AutoApproveMovies, row.AutoApproveMovies),
		ant.Set(&models.Users.AutoApproveTV, row.AutoApproveTV),
		ant.Set(&models.Users.ViewOthersRequests, row.ViewOthersRequests),
		ant.Set(&models.Users.ReportIssues, row.ReportIssues),
		ant.Set(&models.Users.ManageFiles, row.ManageFiles),
		ant.Set(&models.Users.Disabled, row.Disabled),
	)
}

func (r *UserRepository) SetOnlyOwnTitles(ctx context.Context, id domain.UserID, on bool) error {
	return r.update(ctx, id, ant.Set(&models.Users.OnlyOwnTitles, on))
}

func (r *UserRepository) update(ctx context.Context, id domain.UserID, changes ...ant.Assignment) error {
	return only(database.Tables(ctx, r.db).Users.Where(ant.Eq(&models.Users.ID, id)).Update(ctx, changes...))
}
