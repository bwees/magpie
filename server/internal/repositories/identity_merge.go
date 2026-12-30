package repositories

import (
	"context"
	"errors"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

// MergeLocalAdmin gives everything of the local admin to the user into, who becomes the local admin, and
// deletes the old row. A title that both own, or an event that both have a notice of, stays once.
func (r *UserRepository) MergeLocalAdmin(ctx context.Context, local models.UserRow, into domain.UserID) error {
	t := database.Tables(ctx, r.db)
	from, fromText, intoText := local.ID, string(local.ID), string(into)
	ownedByBoth := ant.InSub(&models.TitleOwners.TitleID,
		ant.SubOf(t.TitleOwners.Where(ant.Eq(&models.TitleOwners.UserID, into)), &models.TitleOwners.TitleID))
	noticedByBoth := ant.InSub(&models.Notifications.EventID,
		ant.SubOf(t.Notifications.Where(ant.Eq(&models.Notifications.UserID, intoText)), &models.Notifications.EventID))
	return errors.Join(
		only(t.TitleOwners.Where(ant.Eq(&models.TitleOwners.UserID, from), ownedByBoth).Delete(ctx)),
		only(t.Notifications.Where(ant.Eq(&models.Notifications.UserID, fromText), noticedByBoth).Delete(ctx)),
		reassign(ctx, &t.TitleOwners, &models.TitleOwners.UserID, from, into),
		reassign(ctx, &t.Notifications, &models.Notifications.UserID, fromText, intoText),
		reassign(ctx, &t.NotificationURLs, &models.NotificationURLs.UserID, fromText, intoText),
		reassign(ctx, &t.Requests, &models.Requests.UserID, from, into),
		reassign(ctx, &t.Requests, &models.Requests.DecidedBy, &from, &into),
		reassign(ctx, &t.Issues, &models.Issues.UserID, from, into),
		reassign(ctx, &t.Issues, &models.Issues.ResolvedBy, &fromText, &intoText),
		reassign(ctx, &t.IssueComments, &models.IssueComments.UserID, from, into),
		reassign(ctx, &t.Titles, &models.Titles.RequestedBy, &fromText, &intoText),
		reassign(ctx, &t.APIKeys, &models.APIKeys.UserID, from, into),
		reassign(ctx, &t.Sessions, &models.Sessions.UserID, from, into),
		only(t.Users.Where(ant.Eq(&models.Users.ID, from)).Delete(ctx)),
		r.update(ctx, into,
			ant.Set(&models.Users.Username, local.Username),
			ant.Set(&models.Users.Role, domain.RoleAdmin),
			ant.Set(&models.Users.IsLocalAdmin, true),
			ant.Set(&models.Users.PasswordHash, local.PasswordHash),
		),
	)
}

func reassign[T any, V comparable](ctx context.Context, table *ant.Table[T], column *V, from, into V) error {
	return only(table.Where(ant.Eq(column, from)).Update(ctx, ant.Set(column, into)))
}
