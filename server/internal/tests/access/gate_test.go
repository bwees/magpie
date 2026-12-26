package access_test

import (
	"context"
	"errors"
	"testing"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/apperr"
)

type gateFixture struct {
	gate                            *providers.FileGate
	me, someone                     domain.UserID
	myTitle, otherTitle, quietTitle domain.TitleID
}

func newGateFixture(t *testing.T) gateFixture {
	t.Helper()
	f := gateFixture{
		me:         domain.NewID[domain.UserID](),
		someone:    domain.NewID[domain.UserID](),
		myTitle:    domain.NewID[domain.TitleID](),
		otherTitle: domain.NewID[domain.TitleID](),
		quietTitle: domain.NewID[domain.TitleID](),
	}
	d := databasetest.Open(t)
	requests := seeds.NewRequests(t, d)
	requests.PutRequest(domain.Request{ID: domain.NewID[domain.RequestID](), User: f.me, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &f.myTitle, Status: domain.StatusAvailable})
	requests.PutRequest(domain.Request{ID: domain.NewID[domain.RequestID](), User: f.someone, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &f.otherTitle, Status: domain.StatusAvailable})
	f.gate = providers.NewFileGate(repositories.NewRequestRepository(d))
	return f
}

func TestFileGateAllows(t *testing.T) {
	f := newGateFixture(t)
	manager := domain.Permissions{ManageFiles: true}
	managerSeeingAll := domain.Permissions{ManageFiles: true, ViewOthersRequests: true}
	cases := []struct {
		name        string
		admin       bool
		permissions domain.Permissions
		title       domain.TitleID
		want        bool
	}{
		{"admin, unrequested title", true, domain.Permissions{}, f.quietTitle, true},
		{"requester without the toggle, own title", false, domain.Permissions{ViewOthersRequests: true}, f.myTitle, false},
		{"file manager, own title", false, manager, f.myTitle, true},
		{"file manager, someone else's title", false, manager, f.otherTitle, false},
		{"file manager seeing others' requests, someone else's title", false, managerSeeingAll, f.otherTitle, true},
		{"file manager seeing others' requests, unrequested title", false, managerSeeingAll, f.quietTitle, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			principal := domain.Principal{User: f.me, Admin: c.admin, Permissions: c.permissions}
			got, err := f.gate.Allows(context.Background(), principal, c.title)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("Allows = %v, want %v", got, c.want)
			}
		})
	}
}

func TestFileGateRequireForbidsOthersTitles(t *testing.T) {
	f := newGateFixture(t)
	ctx, manager := context.Background(), domain.Principal{User: f.me, Permissions: domain.Permissions{ManageFiles: true}}

	if err := f.gate.Require(ctx, manager, f.myTitle); err != nil {
		t.Fatalf("own title: %v", err)
	}
	if err := f.gate.Require(ctx, manager, f.otherTitle); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("someone else's title: got %v, want 403", err)
	}
}

func TestFilterKeepsManagedTitles(t *testing.T) {
	f := newGateFixture(t)
	titles := []domain.TitleID{f.myTitle, f.otherTitle, f.myTitle}
	same := func(t domain.TitleID) domain.TitleID { return t }

	manager := domain.Principal{User: f.me, Permissions: domain.Permissions{ManageFiles: true}}
	kept, err := providers.Filter(context.Background(), f.gate, manager, titles, same)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 2 || kept[0] != f.myTitle || kept[1] != f.myTitle {
		t.Fatalf("Filter kept %v, want only %s twice", kept, f.myTitle)
	}

	requester := domain.Principal{User: f.me}
	if kept, err := providers.Filter(context.Background(), f.gate, requester, titles, same); err != nil || len(kept) != 0 {
		t.Fatalf("requester without the toggle: got %v, %v, want nothing", kept, err)
	}
}
