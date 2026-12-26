package repositories

import (
	"context"
	"errors"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// OpenIssueStatuses are the statuses an issue still needs someone in.
var OpenIssueStatuses = []string{domain.IssueStatusOpen, domain.IssueStatusActionPending}

// IssueFilter fields that are nil or empty don't filter.
type IssueFilter struct {
	Statuses []string
	User     *domain.UserID
	Title    *domain.TitleID
}

func (f IssueFilter) conditions() (conditions []ant.Cond) {
	if len(f.Statuses) > 0 {
		conditions = append(conditions, ant.In(&models.Issues.Status, f.Statuses...))
	}
	if f.User != nil {
		conditions = append(conditions, ant.Eq(&models.Issues.UserID, *f.User))
	}
	if f.Title != nil {
		conditions = append(conditions, ant.Eq(&models.Issues.TitleID, *f.Title))
	}
	return conditions
}

func (r *RequestRepository) Issue(ctx context.Context, id domain.IssueID) (domain.Issue, error) {
	row, err := r.IssueRow(ctx, id)
	if err != nil {
		return domain.Issue{}, err
	}
	return row.ToAPI(), nil
}

func (r *RequestRepository) withCommentCount(ctx context.Context) *ant.Query[models.IssueRow] {
	tables := database.Tables(ctx, r.db)
	comments := tables.IssueComments.Where(ant.EqCol(&models.IssueComments.IssueID, &models.Issues.ID))
	return tables.Issues.With(&models.Issues.Comments, ant.SubExpr(comments, countRows).Expr())
}

func (r *RequestRepository) IssueRow(ctx context.Context, id domain.IssueID) (models.IssueRow, error) {
	row, err := one(r.withCommentCount(ctx).Where(ant.Eq(&models.Issues.ID, id)).First(ctx))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, domain.ErrIssueNotFound
	}
	return row, err
}

// Issues returns the issues matching f, newest first.
func (r *RequestRepository) Issues(ctx context.Context, f IssueFilter) ([]models.IssueRow, error) {
	return all(r.withCommentCount(ctx).Where(f.conditions()...).OrderByDesc(&models.Issues.CreatedAt).ThenByDesc(&models.Issues.ID).All(ctx))
}

func (r *RequestRepository) CountIssues(ctx context.Context, f IssueFilter) (int, error) {
	total, err := database.Tables(ctx, r.db).Issues.Where(f.conditions()...).Count(ctx)
	return int(total), err
}

func (r *RequestRepository) SaveIssue(ctx context.Context, row models.IssueRow) error {
	return only(database.Tables(ctx, r.db).Issues.Upsert(ctx, &row, ant.OnConflict(&models.Issues.ID)))
}

func (r *RequestRepository) Comments(ctx context.Context, issue domain.IssueID) ([]models.CommentRow, error) {
	return all(database.Tables(ctx, r.db).IssueComments.Where(ant.Eq(&models.IssueComments.IssueID, issue)).
		OrderBy(&models.IssueComments.CreatedAt).ThenBy(&models.IssueComments.ID).All(ctx))
}

func (r *RequestRepository) AddComment(ctx context.Context, row models.CommentRow) error {
	return database.Tables(ctx, r.db).IssueComments.Insert(ctx, &row)
}
