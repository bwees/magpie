package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

var issueKinds = []string{domain.IssueKindVideo, domain.IssueKindAudio, domain.IssueKindSubtitle, domain.IssueKindOther}

var issueActions = []string{events.IssueActionRegrab, events.IssueActionRerunSubtitles}

// AllIssueStatuses lists every issue status in the order the UI shows them.
var AllIssueStatuses = []string{domain.IssueStatusOpen, domain.IssueStatusActionPending, domain.IssueStatusResolved}

// NewIssue is what a user reports.
type NewIssue struct {
	Title   domain.TitleID
	Episode *domain.EpisodeID
	Kind    string
	Text    string
}

// IssueView is an issue as the HTTP layer shows it.
type IssueView struct {
	domain.Issue
	ReporterName  string
	TitleName     string
	EpisodeInfo   *domain.Episode
	PendingAction string
	ResolvedAt    *time.Time
	ResolvedBy    string
}

// CommentView is one reply in an issue's thread.
type CommentView struct {
	ID         domain.CommentID
	Author     domain.UserID
	AuthorName string
	Body       string
	CreatedAt  time.Time
}

// IssueQuery fields that are nil or empty don't filter.
type IssueQuery struct {
	Statuses  []string
	User      *domain.UserID
	Title     *domain.TitleID
	CountOnly bool
}

type IssueList struct {
	Items []IssueView
	Total int
}

// Report stores an issue on a Title or one of its episodes.
func (s *RequestService) Report(ctx context.Context, viewer domain.Principal, in NewIssue) (IssueView, error) {
	if !viewer.Admin && !viewer.Permissions.ReportIssues {
		return IssueView{}, domain.ErrCannotReport
	}
	in, err := s.checkNewIssue(ctx, in)
	if err != nil {
		return IssueView{}, err
	}
	row := models.IssueRow{
		ID:        domain.NewID[domain.IssueID](),
		UserID:    viewer.User,
		TitleID:   in.Title,
		EpisodeID: in.Episode,
		Kind:      in.Kind,
		Text:      in.Text,
		Status:    domain.IssueStatusOpen,
		CreatedAt: s.clock.Now().UTC(),
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.requests.SaveIssue(ctx, row); err != nil {
			return err
		}
		return s.publish(ctx, events.IssueReported{Issue: row.ID, Title: row.TitleID, Episode: row.EpisodeID, Kind: row.Kind, User: row.UserID})
	})
	if err != nil {
		return IssueView{}, err
	}
	return s.issueView(ctx, row.ID)
}

func (s *RequestService) checkNewIssue(ctx context.Context, in NewIssue) (NewIssue, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return in, domain.ErrInvalidIssue.With("describe the problem")
	}
	if !slices.Contains(issueKinds, in.Kind) {
		return in, domain.ErrInvalidIssue.With("kind must be one of %s", strings.Join(issueKinds, ", "))
	}
	if _, err := s.catalog.Title(ctx, in.Title); errors.Is(err, apperr.ErrNotFound) {
		return in, domain.ErrInvalidIssue.With("unknown title %s", in.Title)
	} else if err != nil {
		return in, err
	}
	if in.Episode == nil {
		return in, nil
	}
	episode, err := s.catalog.Episode(ctx, *in.Episode)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && episode.Title != in.Title) {
		return in, domain.ErrInvalidIssue.With("episode %s isn't in this title", *in.Episode)
	}
	return in, err
}

// Issues lists the issues the viewer may see, newest first. Without ViewOthersRequests that is their own.
func (s *RequestService) Issues(ctx context.Context, viewer domain.Principal, q IssueQuery) (IssueList, error) {
	if !seesEveryone(viewer) {
		if q.User != nil && *q.User != viewer.User {
			return IssueList{}, domain.ErrHiddenReporter
		}
		q.User = &viewer.User
	}
	f := repositories.IssueFilter{Statuses: q.Statuses, User: q.User, Title: q.Title}
	total, err := s.requests.CountIssues(ctx, f)
	if err != nil || q.CountOnly {
		return IssueList{Items: []IssueView{}, Total: total}, err
	}
	rows, err := s.requests.Issues(ctx, f)
	if err != nil {
		return IssueList{}, err
	}
	items, err := s.issueViews(ctx, rows)
	return IssueList{Items: items, Total: total}, err
}

// IssueThread returns an issue the viewer may see with its comments, oldest first.
func (s *RequestService) IssueThread(ctx context.Context, viewer domain.Principal, id domain.IssueID) (IssueView, []CommentView, error) {
	view, err := s.visibleIssue(ctx, viewer, id)
	if err != nil {
		return IssueView{}, nil, err
	}
	rows, err := s.requests.Comments(ctx, id)
	if err != nil {
		return IssueView{}, nil, err
	}
	authors := make([]domain.UserID, 0, len(rows))
	for _, row := range rows {
		authors = append(authors, row.UserID)
	}
	names, err := s.names(ctx, authors)
	if err != nil {
		return IssueView{}, nil, err
	}
	comments := make([]CommentView, 0, len(rows))
	for _, row := range rows {
		comments = append(comments, CommentView{ID: row.ID, Author: row.UserID, AuthorName: names[row.UserID], Body: row.Body, CreatedAt: row.CreatedAt.UTC()})
	}
	return view, comments, nil
}

func (s *RequestService) visibleIssue(ctx context.Context, viewer domain.Principal, id domain.IssueID) (IssueView, error) {
	view, err := s.issueView(ctx, id)
	if err != nil {
		return IssueView{}, err
	}
	if !seesEveryone(viewer) && view.User != viewer.User {
		return IssueView{}, domain.ErrIssueNotFound
	}
	return view, nil
}

// Comment adds a reply by the reporter or an admin.
func (s *RequestService) Comment(ctx context.Context, viewer domain.Principal, id domain.IssueID, body string) (CommentView, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return CommentView{}, domain.ErrInvalidIssue.With("the comment is empty")
	}
	row := models.CommentRow{ID: domain.NewID[domain.CommentID](), IssueID: id, UserID: viewer.User, Body: body, CreatedAt: s.clock.Now().UTC()}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		issue, err := s.ownedIssue(ctx, viewer, id)
		if err != nil {
			return err
		}
		if err := s.requests.AddComment(ctx, row); err != nil {
			return err
		}
		return s.publish(ctx, events.IssueCommented{Issue: id, Author: viewer.User, Reporter: issue.UserID})
	})
	if err != nil {
		return CommentView{}, err
	}
	names, err := s.names(ctx, []domain.UserID{viewer.User})
	return CommentView{ID: row.ID, Author: row.UserID, AuthorName: names[row.UserID], Body: row.Body, CreatedAt: row.CreatedAt}, err
}

// ownedIssue loads an issue the viewer reported, or any issue for an admin. Others' issues they can't
// see are ErrNotFound; ones they can see but didn't report are ErrNotReporter.
func (s *RequestService) ownedIssue(ctx context.Context, viewer domain.Principal, id domain.IssueID) (models.IssueRow, error) {
	issue, err := s.requests.IssueRow(ctx, id)
	switch {
	case err != nil:
		return models.IssueRow{}, err
	case viewer.Admin || issue.UserID == viewer.User:
		return issue, nil
	case seesEveryone(viewer):
		return models.IssueRow{}, domain.ErrNotReporter
	default:
		return models.IssueRow{}, domain.ErrIssueNotFound
	}
}

// RequestAction asks for an event to fix an open issue. A REGRAB while a download for the issue's
// items waits for its import to be mapped is an ErrImportWaiting, unless waitingRemoved says the admin
// removed it (Remove & blocklist) first; Acquisition may not have dropped it yet, so the event names it.
func (s *RequestService) RequestAction(ctx context.Context, id domain.IssueID, action string, waitingRemoved bool) (IssueView, error) {
	if !slices.Contains(issueActions, action) {
		return IssueView{}, domain.ErrInvalidIssue.With("unknown issue action %s", action)
	}
	issue, err := s.requests.IssueRow(ctx, id)
	if err != nil {
		return IssueView{}, err
	}
	requested := events.IssueActionRequested{Issue: id, Title: issue.TitleID, Episode: issue.EpisodeID, Action: action, RemovedDownloads: []domain.DownloadID{}}
	if action == events.IssueActionRegrab {
		waiting, err := s.waitingDownloads(ctx, issue)
		if err != nil {
			return IssueView{}, err
		}
		if len(waiting) > 0 && !waitingRemoved {
			return IssueView{}, domain.ErrImportWaiting.With("%s is waiting for its files to be mapped", waiting[0].ReleaseName)
		}
		for _, d := range waiting {
			requested.RemovedDownloads = append(requested.RemovedDownloads, d.ID)
		}
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.requests.IssueRow(ctx, id)
		if err != nil {
			return err
		}
		if row.Status != domain.IssueStatusOpen {
			return domain.ErrIssueStatus.With("issue is %s", row.Status)
		}
		row.Status, row.PendingAction = domain.IssueStatusActionPending, &action
		if err := s.requests.SaveIssue(ctx, row); err != nil {
			return err
		}
		return s.publish(ctx, requested)
	})
	if err != nil {
		return IssueView{}, err
	}
	return s.issueView(ctx, id)
}

// waitingDownloads are the title's downloads waiting for the user to map their import that hold the
// issue's items: any of them for a movie or a whole-title issue, else those covering its episode.
func (s *RequestService) waitingDownloads(ctx context.Context, issue models.IssueRow) ([]domain.Download, error) {
	downloads, err := s.acquisition.DownloadsForTitle(ctx, issue.TitleID)
	if err != nil {
		return nil, err
	}
	waiting := []domain.Download{}
	for _, d := range downloads {
		if d.State != domain.DownloadStateImportPendingUser || d.RemovedAt != nil {
			continue
		}
		if issue.EpisodeID == nil || len(d.Episodes) == 0 || slices.Contains(d.Episodes, *issue.EpisodeID) {
			waiting = append(waiting, d)
		}
	}
	return waiting, nil
}

// Resolve closes an issue for its reporter or an admin.
func (s *RequestService) Resolve(ctx context.Context, viewer domain.Principal, id domain.IssueID) (IssueView, error) {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		issue, err := s.ownedIssue(ctx, viewer, id)
		if err != nil {
			return err
		}
		if issue.Status == domain.IssueStatusResolved {
			return domain.ErrIssueStatus.With("issue is already resolved")
		}
		return s.resolve(ctx, issue, string(viewer.User))
	})
	if err != nil {
		return IssueView{}, err
	}
	return s.issueView(ctx, id)
}

func (s *RequestService) resolve(ctx context.Context, issue models.IssueRow, by string) error {
	now := s.clock.Now().UTC()
	issue.Status, issue.ResolvedAt, issue.ResolvedBy = domain.IssueStatusResolved, &now, &by
	if err := s.requests.SaveIssue(ctx, issue); err != nil {
		return err
	}
	return s.publish(ctx, events.IssueResolved{Issue: issue.ID, Reporter: issue.UserID, By: by})
}

// ResolveAction resolves the issues on a Title waiting for action whose episode is among episodes. An issue
// on the whole Title, or any issue when episodes is empty (a movie), matches.
func (s *RequestService) ResolveAction(ctx context.Context, action string, title domain.TitleID, episodes []domain.EpisodeID) error {
	issues, err := s.requests.Issues(ctx, repositories.IssueFilter{Statuses: []string{domain.IssueStatusActionPending}, Title: &title})
	if err != nil {
		return err
	}
	for _, issue := range issues {
		matches := issue.EpisodeID == nil || len(episodes) == 0 || slices.Contains(episodes, *issue.EpisodeID)
		if !issue.Pending(action) || !matches {
			continue
		}
		if err := s.resolve(ctx, issue, events.IssueResolvedByAction); err != nil {
			return err
		}
	}
	return nil
}

// CloseForRemovedTitle resolves the open issues of a Title Catalog removed.
func (s *RequestService) CloseForRemovedTitle(ctx context.Context, title domain.TitleID) error {
	issues, err := s.requests.Issues(ctx, repositories.IssueFilter{Statuses: repositories.OpenIssueStatuses, Title: &title})
	if err != nil {
		return err
	}
	for _, issue := range issues {
		if err := s.resolve(ctx, issue, events.IssueResolvedByTitleRemoved); err != nil {
			return err
		}
	}
	return nil
}

func (s *RequestService) issueView(ctx context.Context, id domain.IssueID) (IssueView, error) {
	row, err := s.requests.IssueRow(ctx, id)
	if err != nil {
		return IssueView{}, err
	}
	views, err := s.issueViews(ctx, []models.IssueRow{row})
	if err != nil {
		return IssueView{}, err
	}
	return views[0], nil
}

// issueViews adds the reporters' names and each issue's title name and episode numbering. A title or
// episode Catalog no longer knows shows without them.
func (s *RequestService) issueViews(ctx context.Context, rows []models.IssueRow) ([]IssueView, error) {
	reporters := make([]domain.UserID, 0, len(rows))
	for _, row := range rows {
		reporters = append(reporters, row.UserID)
	}
	names, err := s.names(ctx, reporters)
	if err != nil {
		return nil, err
	}
	titles := map[domain.TitleID]string{}
	views := make([]IssueView, 0, len(rows))
	for _, row := range rows {
		view := IssueView{Issue: row.ToAPI(), ReporterName: names[row.UserID], ResolvedAt: row.ResolvedAt, ResolvedBy: deref(row.ResolvedBy), PendingAction: deref(row.PendingAction)}
		name, known := titles[row.TitleID]
		if !known {
			if name, err = s.titleName(ctx, row.TitleID); err != nil {
				return nil, err
			}
			titles[row.TitleID] = name
		}
		view.TitleName = name
		if row.EpisodeID != nil {
			episode, err := s.catalog.Episode(ctx, *row.EpisodeID)
			switch {
			case err == nil:
				view.EpisodeInfo = &episode
			case !errors.Is(err, apperr.ErrNotFound):
				return nil, err
			}
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *RequestService) titleName(ctx context.Context, id domain.TitleID) (string, error) {
	title, err := s.catalog.Title(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return "", nil
	}
	return title.Name, err
}

// names maps users to their display names. A user Identity no longer knows has none.
func (s *RequestService) names(ctx context.Context, users []domain.UserID) (map[domain.UserID]string, error) {
	ids := make([]domain.UserID, 0, len(users))
	for _, id := range users {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	found, err := s.users.Users(ctx, ids)
	if err != nil {
		return nil, err
	}
	names := map[domain.UserID]string{}
	for _, u := range found {
		names[u.ID] = u.DisplayName
	}
	return names, nil
}
