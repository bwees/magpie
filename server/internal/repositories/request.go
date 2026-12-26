package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

var countRows = ant.SQL[int]("COUNT(*)") // ant.Count has the type int64

// skipExisting names no column, because the key of the request items is an expression.
var skipExisting = ant.WithConflict(new(ant.Conflict).DoNothing())

// RequestFilter fields that are nil or empty don't filter.
type RequestFilter struct {
	Statuses []domain.RequestStatus
	User     *domain.UserID
	Title    *domain.TitleID
	Kind     *domain.MediaKind
	Tmdb     *domain.TmdbID
}

func (f RequestFilter) conditions() (conditions []ant.Cond) {
	if len(f.Statuses) > 0 {
		conditions = append(conditions, ant.In(&models.Requests.Status, f.Statuses...))
	}
	if f.User != nil {
		conditions = append(conditions, ant.Eq(&models.Requests.UserID, *f.User))
	}
	if f.Title != nil {
		conditions = append(conditions, ant.Eq(&models.Requests.TitleID, f.Title))
	}
	if f.Kind != nil {
		conditions = append(conditions, ant.Eq(&models.Requests.Kind, *f.Kind))
	}
	if f.Tmdb != nil {
		conditions = append(conditions, ant.Eq(&models.Requests.TmdbID, *f.Tmdb))
	}
	return conditions
}

// RequestRepository stores requests and their items.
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

func (r *RequestRepository) Requesters(ctx context.Context, title domain.TitleID) ([]domain.UserID, error) {
	requests := database.Tables(ctx, r.db).Requests.Where(ant.Eq(&models.Requests.TitleID, &title), ant.Ne(&models.Requests.Status, domain.StatusDeclined))
	return ant.Pluck(ctx, requests.Distinct(), &models.Requests.UserID)
}

func (r *RequestRepository) RequestedTitles(ctx context.Context, user domain.UserID, anybody bool) ([]domain.TitleID, error) {
	requests := database.Tables(ctx, r.db).Requests.Where(ant.IsNotNull(&models.Requests.TitleID), ant.Ne(&models.Requests.Status, domain.StatusDeclined))
	if !anybody {
		requests = requests.Where(ant.Eq(&models.Requests.UserID, user))
	}
	found, err := ant.Pluck(ctx, requests.Distinct(), &models.Requests.TitleID)
	return all(found, err)
}

func (r *RequestRepository) Owners(ctx context.Context, title domain.TitleID) ([]domain.UserID, error) {
	return ant.Pluck(ctx, database.Tables(ctx, r.db).TitleOwners.Where(ant.Eq(&models.TitleOwners.TitleID, title)), &models.TitleOwners.UserID)
}

// OwnedTitles returns the Titles in the user's library.
func (r *RequestRepository) OwnedTitles(ctx context.Context, user domain.UserID) ([]domain.TitleID, error) {
	return ant.Pluck(ctx, database.Tables(ctx, r.db).TitleOwners.Where(ant.Eq(&models.TitleOwners.UserID, user)), &models.TitleOwners.TitleID)
}

// OwnersByTitle returns the owners of every Title that has one.
func (r *RequestRepository) OwnersByTitle(ctx context.Context) (map[domain.TitleID][]domain.UserID, error) {
	rows, err := database.Tables(ctx, r.db).TitleOwners.All(ctx)
	if err != nil {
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
	rows := make([]*models.OwnerRow, 0, len(users))
	for _, user := range users {
		rows = append(rows, &models.OwnerRow{TitleID: title, UserID: user})
	}
	added, err := database.Tables(ctx, r.db).TitleOwners.InsertMany(ctx, rows, skipExisting)
	return added > 0, err
}

// RemoveOwner removes the user from the Title's owners and reports whether they were one.
func (r *RequestRepository) RemoveOwner(ctx context.Context, title domain.TitleID, user domain.UserID) (bool, error) {
	removed, err := database.Tables(ctx, r.db).TitleOwners.Where(ant.Eq(&models.TitleOwners.TitleID, title), ant.Eq(&models.TitleOwners.UserID, user)).Delete(ctx)
	return removed > 0, err
}

func (r *RequestRepository) ForgetOwners(ctx context.Context, title domain.TitleID) error {
	return only(database.Tables(ctx, r.db).TitleOwners.Where(ant.Eq(&models.TitleOwners.TitleID, title)).Delete(ctx))
}

// DeleteUserRequests deletes the user's requests for the Title: the ones linked to it, and the ones still
// waiting for it by TMDB ID. It returns the deleted rows.
func (r *RequestRepository) DeleteUserRequests(ctx context.Context, user domain.UserID, title domain.Title) ([]models.RequestRow, error) {
	waits := ant.And(ant.Eq(&models.Requests.Kind, title.Kind), ant.Eq(&models.Requests.TmdbID, title.External.Tmdb))
	return all(database.Tables(ctx, r.db).Requests.
		Where(ant.Eq(&models.Requests.UserID, user), ant.Or(ant.Eq(&models.Requests.TitleID, &title.ID), waits)).DeleteReturning(ctx))
}

// withItemCounts selects requests with their item progress.
func (r *RequestRepository) withItemCounts(ctx context.Context) *ant.Query[models.RequestRow] {
	tables := database.Tables(ctx, r.db)
	items := tables.RequestItems.Where(ant.EqCol(&models.RequestItems.RequestID, &models.Requests.ID))
	return tables.Requests.
		With(&models.Requests.TotalItems, ant.SubExpr(items, countRows).Expr()).
		With(&models.Requests.AvailableItems, ant.SubExpr(items.Where(ant.IsNotNull(&models.RequestItems.AvailableAt)), countRows).Expr())
}

func (r *RequestRepository) RequestRow(ctx context.Context, id domain.RequestID) (models.RequestRow, error) {
	row, err := one(r.withItemCounts(ctx).Where(ant.Eq(&models.Requests.ID, id)).First(ctx))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, domain.ErrRequestNotFound
	}
	return row, err
}

// Requests returns the requests matching f, newest first.
func (r *RequestRepository) Requests(ctx context.Context, f RequestFilter) ([]models.RequestRow, error) {
	return all(r.withItemCounts(ctx).Where(f.conditions()...).OrderByDesc(&models.Requests.CreatedAt).ThenByDesc(&models.Requests.ID).All(ctx))
}

type statusCount struct {
	Status domain.RequestStatus
	Count  int64
}

var statusCounts = ant.Fields[statusCount]()

// CountByStatus counts the requests matching f in each status.
func (r *RequestRepository) CountByStatus(ctx context.Context, f RequestFilter) (map[domain.RequestStatus]int, error) {
	counts, err := ant.Project[statusCount](database.Tables(ctx, r.db).Requests.Where(f.conditions()...).GroupBy(&models.Requests.Status),
		ant.Into(&statusCounts.Status, &models.Requests.Status), ant.IntoExpr(&statusCounts.Count, ant.Count())).All(ctx)
	byStatus := map[domain.RequestStatus]int{}
	for _, c := range counts {
		byStatus[c.Status] = int(c.Count)
	}
	return byStatus, err
}

func (r *RequestRepository) Create(ctx context.Context, row models.RequestRow) error {
	return database.Tables(ctx, r.db).Requests.Insert(ctx, row.Stored())
}

func (r *RequestRepository) Save(ctx context.Context, row models.RequestRow) error {
	return only(database.Tables(ctx, r.db).Requests.Upsert(ctx, row.Stored(), ant.OnConflict(&models.Requests.ID)))
}

func (r *RequestRepository) Delete(ctx context.Context, id domain.RequestID) error {
	return only(database.Tables(ctx, r.db).Requests.Where(ant.Eq(&models.Requests.ID, id)).Delete(ctx))
}

// MarkItemsAvailable sets availableAt on a request's items that don't have it yet: its movie item when
// episodes is nil, else the items for those episodes.
func (r *RequestRepository) MarkItemsAvailable(ctx context.Context, id domain.RequestID, episodes []domain.EpisodeID, at time.Time) error {
	which := ant.IsNull(&models.RequestItems.EpisodeID)
	if episodes != nil {
		which = ant.In(&models.RequestItems.EpisodeID, ant.Pointers(episodes)...)
	}
	return only(database.Tables(ctx, r.db).RequestItems.Where(ant.Eq(&models.RequestItems.RequestID, id), ant.IsNull(&models.RequestItems.AvailableAt), which).
		Update(ctx, ant.Set(&models.RequestItems.AvailableAt, &at)))
}

// AddItems stores the items a request doesn't have yet and reports whether any were new.
func (r *RequestRepository) AddItems(ctx context.Context, items []models.ItemRow) (bool, error) {
	added, err := database.Tables(ctx, r.db).RequestItems.InsertMany(ctx, ant.Pointers(items), skipExisting)
	return added > 0, err
}
