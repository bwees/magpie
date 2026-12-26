package repositories_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/apperr"
)

var requestStart = time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)

func TestRequestsOfATitle(t *testing.T) {
	ctx, d := t.Context(), databasetest.Open(t)
	repo, stored := repositories.NewRequestRepository(d), seeds.NewRequests(t, d)
	dune, other := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	alice, bob, carol := domain.NewID[domain.UserID](), domain.NewID[domain.UserID](), domain.NewID[domain.UserID]()
	put := func(user domain.UserID, title *domain.TitleID, status domain.RequestStatus, age, available, total int) domain.RequestID {
		r := domain.Request{
			ID: domain.NewID[domain.RequestID](), User: user, Kind: domain.MediaKindMovie, Tmdb: 693134, Title: title, Scope: domain.ScopeMovie,
			Status: status, CreatedAt: requestStart.Add(time.Duration(age) * time.Hour), AvailableItems: available, TotalItems: total,
		}
		stored.PutRequest(r)
		return r.ID
	}
	again := put(alice, &dune, domain.StatusPartiallyAvailable, 2, 1, 3)
	put(bob, nil, domain.StatusPending, 4, 0, 0)
	oldest := put(alice, &dune, domain.StatusAvailable, 0, 0, 0)
	newest := put(carol, &dune, domain.StatusFailed, 3, 0, 0)
	declined := put(bob, &dune, domain.StatusDeclined, 1, 0, 0)

	if _, err := repo.Request(ctx, domain.NewID[domain.RequestID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown request: err = %v, want ErrNotFound", err)
	}
	got, err := repo.Request(ctx, again)
	if err != nil || got.User != alice || got.Status != domain.StatusPartiallyAvailable || got.Title == nil || *got.Title != dune ||
		got.AvailableItems != 1 || got.TotalItems != 3 {
		t.Errorf("Request = %+v, %v", got, err)
	}

	list, err := repo.Requests(ctx, repositories.RequestFilter{Title: &dune})
	if want := []domain.RequestID{newest, again, declined, oldest}; err != nil || !slices.EqualFunc(list, want, func(r models.RequestRow, id domain.RequestID) bool { return r.ID == id }) {
		t.Errorf("Requests = %+v, %v, want newest first %v", list, err, want)
	}
	if none, err := repo.Requests(ctx, repositories.RequestFilter{Title: &other}); err != nil || none == nil || len(none) != 0 {
		t.Errorf("Requests of a title without requests = %#v, %v, want an empty slice", none, err)
	}

	if users, err := repo.Requesters(ctx, dune); err != nil || !sameIDs(users, alice, carol) {
		t.Errorf("Requesters = %v, %v, want each user once, without the declined one", users, err)
	}
	if none, err := repo.Requesters(ctx, other); err != nil || len(none) != 0 {
		t.Errorf("Requesters of a title without requests = %v, %v", none, err)
	}
}

func TestOwnersOfATitle(t *testing.T) {
	d := databasetest.Open(t)
	repo := repositories.NewRequestRepository(d)
	title, alice, bob := domain.NewID[domain.TitleID](), domain.NewID[domain.UserID](), domain.NewID[domain.UserID]()
	seeds.NewRequests(t, d).PutOwners(title, []domain.UserID{alice, bob})

	if owners, err := repo.Owners(t.Context(), title); err != nil || !sameIDs(owners, alice, bob) {
		t.Errorf("Owners = %v, %v", owners, err)
	}
	if none, err := repo.Owners(t.Context(), domain.NewID[domain.TitleID]()); err != nil || none == nil || len(none) != 0 {
		t.Errorf("Owners without owners = %#v, %v, want an empty slice", none, err)
	}
}

func TestIssuesOfATitle(t *testing.T) {
	ctx, d := t.Context(), databasetest.Open(t)
	repo, stored := repositories.NewRequestRepository(d), seeds.NewRequests(t, d)
	dune, other, episode := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID](), domain.NewID[domain.EpisodeID]()
	put := func(title domain.TitleID, status string, age int) domain.Issue {
		i := domain.Issue{
			ID: domain.NewID[domain.IssueID](), User: domain.NewID[domain.UserID](), Title: title, Episode: &episode, Kind: domain.IssueKindVideo,
			Status: status, CreatedAt: requestStart.Add(time.Duration(age) * time.Hour), Comments: age,
		}
		stored.PutIssue(i)
		return i
	}
	first := put(dune, domain.IssueStatusOpen, 1)
	resolved := put(dune, domain.IssueStatusResolved, 0)
	last := put(dune, domain.IssueStatusOpen, 3)
	pending := put(other, domain.IssueStatusActionPending, 2)

	for name, c := range map[string]struct {
		title *domain.TitleID
		want  []domain.Issue
	}{
		"every title": {nil, []domain.Issue{last, pending, first}},
		"one title":   {&dune, []domain.Issue{last, first}},
	} {
		got, err := repo.Issues(ctx, repositories.IssueFilter{Statuses: repositories.OpenIssueStatuses, Title: c.title})
		if err != nil || !slices.EqualFunc(got, c.want, func(a models.IssueRow, b domain.Issue) bool { return a.ID == b.ID }) {
			t.Errorf("open issues of %s = %+v, %v, want newest first %+v", name, got, err, c.want)
		}
	}

	if got, err := repo.Issue(ctx, resolved.ID); err != nil || got.Status != domain.IssueStatusResolved {
		t.Errorf("resolved issue = %+v, %v", got, err)
	}
	if _, err := repo.Issue(ctx, domain.NewID[domain.IssueID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown issue: err = %v, want ErrNotFound", err)
	}
	got, err := repo.Issue(ctx, last.ID)
	if err != nil || got.Comments != last.Comments || got.Episode == nil || *got.Episode != episode || got.User != last.User || !got.CreatedAt.Equal(last.CreatedAt) {
		t.Errorf("Issue = %+v, %v, want %+v", got, err, last)
	}
}

// sameIDs compares without the order.
func sameIDs[ID ~string](got []ID, want ...ID) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}
