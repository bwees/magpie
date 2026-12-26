package repositories

import (
	"context"
	"errors"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"gorm.io/gorm"
)

const withCommentCount = "issues.*, " +
	"(SELECT COUNT(*) FROM issue_comments c WHERE c.issue_id = issues.id) AS comments"

// OpenIssueStatuses are the statuses an issue still needs someone in.
var OpenIssueStatuses = []string{domain.IssueStatusOpen, domain.IssueStatusActionPending}

// IssueFilter fields that are nil or empty don't filter.
type IssueFilter struct {
	Statuses []string
	User     *domain.UserID
	Title    *domain.TitleID
}

func (f IssueFilter) apply(query *gorm.DB) *gorm.DB {
	if len(f.Statuses) > 0 {
		query = query.Where("status IN ?", f.Statuses)
	}
	if f.User != nil {
		query = query.Where("user_id = ?", *f.User)
	}
	if f.Title != nil {
		query = query.Where("title_id = ?", *f.Title)
	}
	return query
}

func (r *RequestRepository) OpenIssues(ctx context.Context, title *domain.TitleID) ([]domain.Issue, error) {
	rows, err := r.Issues(ctx, IssueFilter{Statuses: OpenIssueStatuses, Title: title})
	if err != nil {
		return nil, err
	}
	issues := make([]domain.Issue, 0, len(rows))
	for _, row := range rows {
		issues = append(issues, row.ToAPI())
	}
	return issues, nil
}

func (r *RequestRepository) Issue(ctx context.Context, id domain.IssueID) (domain.Issue, error) {
	row, err := r.IssueRow(ctx, id)
	if err != nil {
		return domain.Issue{}, err
	}
	return row.ToAPI(), nil
}

func (r *RequestRepository) IssueRow(ctx context.Context, id domain.IssueID) (models.IssueRow, error) {
	var row models.IssueRow
	err := r.db.Conn(ctx).Select(withCommentCount).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.IssueRow{}, domain.ErrIssueNotFound
	}
	return row, err
}

func (r *RequestRepository) Issues(ctx context.Context, f IssueFilter) ([]models.IssueRow, error) {
	rows := []models.IssueRow{}
	err := f.apply(r.db.Conn(ctx).Select(withCommentCount)).Order(orderNewestFirst).Find(&rows).Error
	return rows, err
}

func (r *RequestRepository) CountIssues(ctx context.Context, f IssueFilter) (int, error) {
	var total int64
	err := f.apply(r.db.Conn(ctx).Model(&models.IssueRow{})).Count(&total).Error
	return int(total), err
}

func (r *RequestRepository) SaveIssue(ctx context.Context, row models.IssueRow) error {
	return r.db.Conn(ctx).Save(&row).Error
}

func (r *RequestRepository) Comments(ctx context.Context, issue domain.IssueID) ([]models.CommentRow, error) {
	rows := []models.CommentRow{}
	err := r.db.Conn(ctx).Where("issue_id = ?", issue).Order("created_at, id").Find(&rows).Error
	return rows, err
}

func (r *RequestRepository) AddComment(ctx context.Context, row models.CommentRow) error {
	return r.db.Conn(ctx).Create(&row).Error
}
