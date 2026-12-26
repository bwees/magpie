package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	orderNewestFirst = "created_at DESC, id DESC"
	withItemCounts   = "requests_requests.*, " +
		"(SELECT COUNT(*) FROM requests_request_items i WHERE i.request_id = requests_requests.id) AS total_items, " +
		"(SELECT COUNT(*) FROM requests_request_items i WHERE i.request_id = requests_requests.id AND i.available_at IS NOT NULL) AS available_items"
)

// RequestFilter fields that are nil or empty don't filter.
type RequestFilter struct {
	Statuses []domain.RequestStatus
	User     *domain.UserID
	Title    *domain.TitleID
	Kind     *domain.MediaKind
	Tmdb     *domain.TmdbID
}

func (f RequestFilter) apply(query *gorm.DB) *gorm.DB {
	if len(f.Statuses) > 0 {
		query = query.Where("status IN ?", f.Statuses)
	}
	if f.User != nil {
		query = query.Where("user_id = ?", *f.User)
	}
	if f.Title != nil {
		query = query.Where("title_id = ?", *f.Title)
	}
	if f.Kind != nil {
		query = query.Where("kind = ?", *f.Kind)
	}
	if f.Tmdb != nil {
		query = query.Where("tmdb_id = ?", *f.Tmdb)
	}
	return query
}

// RequestRepository stores requests and their items. Internal reads take a connection
// so the service can read inside its own write transaction.
type RequestRepository struct {
	db *database.DB
}

func NewRequestRepository(d *database.DB) *RequestRepository {
	return &RequestRepository{db: d}
}

func (r *RequestRepository) Request(ctx context.Context, id domain.RequestID) (domain.Request, error) {
	row, err := r.RequestRow(ctx, id)
	if err != nil {
		return domain.Request{}, err
	}
	return row.ToAPI(), nil
}

func (r *RequestRepository) RequestsForTitle(ctx context.Context, title domain.TitleID) ([]domain.Request, error) {
	rows, err := r.Requests(ctx, RequestFilter{Title: &title})
	if err != nil {
		return nil, err
	}
	requests := make([]domain.Request, 0, len(rows))
	for _, row := range rows {
		requests = append(requests, row.ToAPI())
	}
	return requests, nil
}

func (r *RequestRepository) Requesters(ctx context.Context, title domain.TitleID) ([]domain.UserID, error) {
	users := []domain.UserID{}
	err := r.db.Conn(ctx).Model(&models.RequestRow{}).Distinct("user_id").
		Where("title_id = ? AND status <> ?", title, domain.StatusDeclined).Pluck("user_id", &users).Error
	return users, err
}

func (r *RequestRepository) RequestedTitles(ctx context.Context, user domain.UserID, anybody bool) ([]domain.TitleID, error) {
	query := r.db.Conn(ctx).Model(&models.RequestRow{}).Where("title_id IS NOT NULL AND status <> ?", domain.StatusDeclined)
	if !anybody {
		query = query.Where("user_id = ?", user)
	}
	titles := []domain.TitleID{}
	return titles, query.Distinct("title_id").Pluck("title_id", &titles).Error
}

func (r *RequestRepository) Owners(ctx context.Context, title domain.TitleID) ([]domain.UserID, error) {
	return r.OwnersRow(ctx, title)
}

func (r *RequestRepository) OwnersRow(ctx context.Context, title domain.TitleID) ([]domain.UserID, error) {
	users := []domain.UserID{}
	err := r.db.Conn(ctx).Model(&models.OwnerRow{}).Where("title_id = ?", title).Pluck("user_id", &users).Error
	return users, err
}

// OwnedTitles returns the Titles in the user's library.
func (r *RequestRepository) OwnedTitles(ctx context.Context, user domain.UserID) ([]domain.TitleID, error) {
	titles := []domain.TitleID{}
	err := r.db.Conn(ctx).Model(&models.OwnerRow{}).Where("user_id = ?", user).Pluck("title_id", &titles).Error
	return titles, err
}

// OwnersByTitle returns the owners of every Title that has one.
func (r *RequestRepository) OwnersByTitle(ctx context.Context) (map[domain.TitleID][]domain.UserID, error) {
	var rows []models.OwnerRow
	if err := r.db.Conn(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	owners := map[domain.TitleID][]domain.UserID{}
	for _, row := range rows {
		owners[row.TitleID] = append(owners[row.TitleID], row.UserID)
	}
	return owners, nil
}

// AddOwners adds the users to the Title's owners and reports whether any of them were new.
func (r *RequestRepository) AddOwners(ctx context.Context, title domain.TitleID, users []domain.UserID) (bool, error) {
	if len(users) == 0 {
		return false, nil
	}
	rows := make([]models.OwnerRow, 0, len(users))
	for _, user := range users {
		rows = append(rows, models.OwnerRow{TitleID: title, UserID: user})
	}
	result := r.db.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows)
	return result.RowsAffected > 0, result.Error
}

// RemoveOwner removes the user from the Title's owners and reports whether they were one.
func (r *RequestRepository) RemoveOwner(ctx context.Context, title domain.TitleID, user domain.UserID) (bool, error) {
	result := r.db.Conn(ctx).Where("title_id = ? AND user_id = ?", title, user).Delete(&models.OwnerRow{})
	return result.RowsAffected > 0, result.Error
}

func (r *RequestRepository) ForgetOwners(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.OwnerRow{}).Error
}

// DeleteUserRequests deletes the user's requests for the Title: the ones linked to it, and the ones still
// waiting for it by TMDB ID. It returns the deleted rows.
func (r *RequestRepository) DeleteUserRequests(ctx context.Context, user domain.UserID, title domain.Title) ([]models.RequestRow, error) {
	var rows []models.RequestRow
	query := r.db.Conn(ctx).Where("user_id = ? AND (title_id = ? OR (kind = ? AND tmdb_id = ?))", user, title.ID, title.Kind, title.External.Tmdb)
	if err := query.Find(&rows).Error; err != nil || len(rows) == 0 {
		return rows, err
	}
	return rows, r.db.Conn(ctx).Delete(&rows).Error
}

func (r *RequestRepository) RequestRow(ctx context.Context, id domain.RequestID) (models.RequestRow, error) {
	var row models.RequestRow
	err := r.db.Conn(ctx).Select(withItemCounts).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.RequestRow{}, domain.ErrRequestNotFound
	}
	return row, err
}

func (r *RequestRepository) Requests(ctx context.Context, f RequestFilter) ([]models.RequestRow, error) {
	rows := []models.RequestRow{}
	err := f.apply(r.db.Conn(ctx).Select(withItemCounts)).Order(orderNewestFirst).Find(&rows).Error
	return rows, err
}

// CountByStatus counts the requests matching f in each status.
func (r *RequestRepository) CountByStatus(ctx context.Context, f RequestFilter) (map[domain.RequestStatus]int, error) {
	var counts []struct {
		Status domain.RequestStatus
		Count  int
	}
	err := f.apply(r.db.Conn(ctx).Model(&models.RequestRow{})).Select("status, COUNT(*) AS count").Group("status").Find(&counts).Error
	byStatus := map[domain.RequestStatus]int{}
	for _, c := range counts {
		byStatus[c.Status] = c.Count
	}
	return byStatus, err
}

func (r *RequestRepository) Create(ctx context.Context, row models.RequestRow) error {
	return r.db.Conn(ctx).Create(row.Stored()).Error
}

func (r *RequestRepository) Save(ctx context.Context, row models.RequestRow) error {
	return r.db.Conn(ctx).Save(row.Stored()).Error
}

func (r *RequestRepository) Delete(ctx context.Context, id domain.RequestID) error {
	return r.db.Conn(ctx).Where("id = ?", id).Delete(&models.RequestRow{}).Error
}

// MarkItemsAvailable sets availableAt on a request's items that don't have it yet: its movie item when
// episodes is nil, else the items for those episodes.
func (r *RequestRepository) MarkItemsAvailable(ctx context.Context, id domain.RequestID, episodes []domain.EpisodeID, at time.Time) error {
	query := r.db.Conn(ctx).Model(&models.ItemRow{}).Where("request_id = ? AND available_at IS NULL", id)
	if episodes == nil {
		query = query.Where("episode_id IS NULL")
	} else {
		query = query.Where("episode_id IN ?", episodes)
	}
	return query.Update("available_at", at).Error
}

// AddItems stores the items a request doesn't have yet and reports whether any were new.
func (r *RequestRepository) AddItems(ctx context.Context, items []models.ItemRow) (bool, error) {
	if len(items) == 0 {
		return false, nil
	}
	result := r.db.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&items)
	return result.RowsAffected > 0, result.Error
}
