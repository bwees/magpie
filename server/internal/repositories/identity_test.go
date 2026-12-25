package repositories_test

import (
	"errors"
	"slices"
	"testing"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"

	"github.com/bwees/gusset/apperr"
)

func TestUserRepository(t *testing.T) {
	db := databasetest.Open(t)
	repo := repositories.NewUserRepository(db)
	users := seeds.NewUsers(t, db)
	put := func(username string, role domain.Role, permissions domain.Permissions, disabled bool) domain.UserID {
		id := domain.NewID[domain.UserID]()
		users.Put(domain.User{ID: id, Username: username, DisplayName: username, Role: role, Permissions: permissions, Disabled: disabled})
		return id
	}
	toggles := domain.Permissions{ReportIssues: true}
	carol := put("carol", domain.RoleAdmin, domain.Permissions{}, false)
	alice := put("alice", domain.RoleAdmin, domain.Permissions{}, false)
	bob := put("bob", domain.RoleRequester, toggles, false)
	dave := put("dave", domain.RoleAdmin, domain.Permissions{}, true)
	unknown := domain.NewID[domain.UserID]()

	if _, err := repo.User(t.Context(), unknown); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown user: err = %v, want ErrNotFound", err)
	}
	all := domain.Permissions{AutoApproveMovies: true, AutoApproveTV: true, ViewOthersRequests: true, ReportIssues: true, ManageFiles: true}
	for id, want := range map[domain.UserID]domain.Permissions{alice: all, bob: toggles} {
		if got, err := repo.User(t.Context(), id); err != nil || got.Permissions != want {
			t.Errorf("%s has %+v, %v; want %+v", got.Username, got.Permissions, err, want)
		}
	}
	if got, err := repo.User(t.Context(), dave); err != nil || !got.Disabled {
		t.Errorf("disabled user = %+v, %v", got, err)
	}

	assertUsers := func(name string, got []domain.User, err error, want ...domain.UserID) {
		t.Helper()
		ids := make([]domain.UserID, 0, len(got))
		for _, u := range got {
			ids = append(ids, u.ID)
		}
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("%s = %v, %v; want %v", name, ids, err, want)
		}
	}
	got, err := repo.Users(t.Context(), []domain.UserID{bob, unknown, carol})
	assertUsers("Users without the unknown one, in the order of the input", got, err, bob, carol)
	got, err = repo.Admins(t.Context())
	assertUsers("enabled admins by username", got, err, alice, carol)
	got, err = repo.All(t.Context())
	assertUsers("all users by username", got, err, alice, bob, carol, dave)
}
