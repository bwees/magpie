package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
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

const (
	byID            = "id = ?"
	byIDs           = "id IN ?"
	byUsername      = "username = ?"
	byJellyfinID    = "jellyfin_user_id = ?"
	byRole          = "role = ?"
	byEnabled       = "NOT disabled"
	byLocalAdmin    = "is_local_admin"
	orderByUsername = "username"
)

// UserRepository stores users and sessions.
type UserRepository struct {
	db *database.DB
}

func NewUserRepository(d *database.DB) *UserRepository {
	return &UserRepository{db: d}
}

func (r *UserRepository) User(ctx context.Context, id domain.UserID) (domain.User, error) {
	var row models.UserRow
	err := r.db.Conn(ctx).Where(byID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.User{}, apperr.ErrNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return row.User(), nil
}

func (r *UserRepository) Users(ctx context.Context, ids []domain.UserID) ([]domain.User, error) {
	var rows []models.UserRow
	if err := r.db.Conn(ctx).Where(byIDs, ids).Find(&rows).Error; err != nil {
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

func (r *UserRepository) Admins(ctx context.Context) ([]domain.User, error) {
	return r.list(r.db.Conn(ctx).Where(byRole, domain.RoleAdmin).Where(byEnabled))
}

func (r *UserRepository) All(ctx context.Context) ([]domain.User, error) {
	return r.list(r.db.Conn(ctx))
}

func (r *UserRepository) list(query *gorm.DB) ([]domain.User, error) {
	var rows []models.UserRow
	if err := query.Order(orderByUsername).Find(&rows).Error; err != nil {
		return nil, err
	}
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, row.User())
	}
	return users, nil
}

func (r *UserRepository) AdminExists(ctx context.Context) (bool, error) {
	var rows []models.UserRow
	if err := r.db.Conn(ctx).Where(byRole, domain.RoleAdmin).Limit(1).Find(&rows).Error; err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

// LocalAdminByUsername matches case-insensitively, as the username column does.
func (r *UserRepository) LocalAdminByUsername(ctx context.Context, username string) (models.UserRow, error) {
	var row models.UserRow
	err := r.db.Conn(ctx).Where(byLocalAdmin).Where(byUsername, username).Take(&row).Error
	return row, err
}

func (r *UserRepository) UserRow(ctx context.Context, id domain.UserID) (models.UserRow, error) {
	var row models.UserRow
	err := r.db.Conn(ctx).Where(byID, id).Take(&row).Error
	return row, err
}

func (r *UserRepository) InsertUser(ctx context.Context, row models.UserRow) error {
	return r.db.Conn(ctx).Create(&row).Error
}

func (r *UserRepository) SetPasswordHash(ctx context.Context, id domain.UserID, hash string) error {
	return r.db.Conn(ctx).Model(&models.UserRow{}).Where(byID, id).Update("password_hash", hash).Error
}

func (r *UserRepository) SetLastLogin(ctx context.Context, id domain.UserID, at time.Time) error {
	return r.db.Conn(ctx).Model(&models.UserRow{}).Where(byID, id).Update("last_login_at", at).Error
}

func (r *UserRepository) UserByJellyfinID(ctx context.Context, jellyfinID string) (models.UserRow, error) {
	var row models.UserRow
	err := r.db.Conn(ctx).Where(byJellyfinID, jellyfinID).Take(&row).Error
	return row, err
}

// UsernameTaken matches case-insensitively, as the username column does.
func (r *UserRepository) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var rows []models.UserRow
	if err := r.db.Conn(ctx).Where(byUsername, username).Limit(1).Find(&rows).Error; err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}

func (r *UserRepository) AllRows(ctx context.Context) ([]models.UserRow, error) {
	var rows []models.UserRow
	err := r.db.Conn(ctx).Order(orderByUsername).Find(&rows).Error
	return rows, err
}

func (r *UserRepository) EnabledAdminCount(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.Conn(ctx).Model(&models.UserRow{}).Where(byRole, domain.RoleAdmin).Where(byEnabled).Count(&n).Error
	return n, err
}

func (r *UserRepository) RecordLogin(ctx context.Context, id domain.UserID, displayName string, at time.Time) error {
	return r.db.Conn(ctx).Model(&models.UserRow{}).Where(byID, id).
		Updates(map[string]any{"display_name": displayName, "last_login_at": at}).Error
}

// SaveAccess writes the role, permission toggles and disabled flag of row.
func (r *UserRepository) SaveAccess(ctx context.Context, row models.UserRow) error {
	return r.db.Conn(ctx).Model(&models.UserRow{}).Where(byID, row.ID).Updates(map[string]any{
		"role":                 row.Role,
		"auto_approve_movies":  row.AutoApproveMovies,
		"auto_approve_tv":      row.AutoApproveTV,
		"view_others_requests": row.ViewOthersRequests,
		"report_issues":        row.ReportIssues,
		"manage_files":         row.ManageFiles,
		"disabled":             row.Disabled,
	}).Error
}

func (r *UserRepository) SetOnlyOwnTitles(ctx context.Context, id domain.UserID, on bool) error {
	return r.db.Conn(ctx).Model(&models.UserRow{}).Where(byID, id).Update("only_own_titles", on).Error
}
