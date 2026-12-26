// Package access decides who may manage a title's media files: view and delete them, search for
// replacements and handle their downloads and subtitles.
package access

import (
	"context"
	"slices"

	"magpie/internal/domain"
	requestsapi "magpie/internal/requests/api"

	"github.com/bwees/gusset/apperr"
)

var errForbidden = apperr.Forbidden("you can't manage this title's files")

// FileGate lets admins manage every title's files, and users with ManageFiles the titles whose requests
// they may see: their own, or every requested title with ViewOthersRequests.
type FileGate struct {
	requests requestsapi.Reader
}

func NewFileGate(requests requestsapi.Reader) *FileGate {
	return &FileGate{requests: requests}
}

// Require returns an error unless the user may manage the title's files.
func (g *FileGate) Require(ctx context.Context, user domain.Principal, title domain.TitleID) error {
	allowed, err := g.Allows(ctx, user, title)
	if err == nil && !allowed {
		err = errForbidden
	}
	return err
}

func (g *FileGate) Allows(ctx context.Context, user domain.Principal, title domain.TitleID) (bool, error) {
	if user.Admin {
		return true, nil
	}
	if !user.Permissions.ManageFiles {
		return false, nil
	}
	requesters, err := g.requests.Requesters(ctx, title)
	if err != nil {
		return false, err
	}
	return slices.Contains(requesters, user.User) || (user.Permissions.ViewOthersRequests && len(requesters) > 0), nil
}

// Filter keeps the items whose title the user may manage.
func Filter[T any](ctx context.Context, g *FileGate, user domain.Principal, items []T, titleOf func(T) domain.TitleID) ([]T, error) {
	if user.Admin {
		return items, nil
	}
	allowed := map[domain.TitleID]bool{}
	kept := make([]T, 0, len(items))
	for _, item := range items {
		title := titleOf(item)
		ok, seen := allowed[title]
		if !seen {
			var err error
			if ok, err = g.Allows(ctx, user, title); err != nil {
				return nil, err
			}
			allowed[title] = ok
		}
		if ok {
			kept = append(kept, item)
		}
	}
	return kept, nil
}
