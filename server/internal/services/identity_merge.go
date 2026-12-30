package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrAlreadyMerged   = apperr.New(apperr.KindConflict, "already_merged", "the local admin already has a Jellyfin account")
	ErrNotJellyfinUser = apperr.New(apperr.KindInvalid, "not_jellyfin_user", "only an enabled Jellyfin user can become the local admin")
)

// MergeLocalAdmin makes the local admin and the Jellyfin user id one user, with both ways to sign in. The
// Jellyfin user's ID stays, because the tags and the policy in Jellyfin have it.
func (s *IdentityService) MergeLocalAdmin(ctx context.Context, principal domain.Principal, id domain.UserID) (domain.User, error) {
	var merged domain.User
	err := s.db.Write(ctx, func(ctx context.Context) error {
		local, err := s.users.UserRow(ctx, principal.User)
		if err != nil {
			return err
		}
		if !local.IsLocalAdmin {
			return ErrNotLocalAdmin
		}
		if local.JellyfinUserID != nil {
			return ErrAlreadyMerged
		}
		target, err := s.users.UserRow(ctx, id)
		if errors.Is(err, apperr.ErrNotFound) {
			return ErrNoSuchUser
		}
		if err != nil {
			return err
		}
		if target.JellyfinUserID == nil || target.Disabled {
			return ErrNotJellyfinUser
		}
		titles, err := s.requests.OwnedTitles(ctx, local.ID)
		if err != nil {
			return err
		}
		if err := s.users.MergeLocalAdmin(ctx, local, target.ID); err != nil {
			return err
		}
		for _, title := range titles {
			if err := s.jobs.Enqueue(ctx, TagTitle{Title: title}); err != nil {
				return err
			}
		}
		for _, user := range []domain.UserID{local.ID, target.ID} {
			if err := s.events.Publish(ctx, events.AccessChanged{User: user}); err != nil {
				return err
			}
		}
		merged, err = s.users.User(ctx, target.ID)
		return err
	})
	return merged, err
}
