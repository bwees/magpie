package services

import (
	"context"
	"errors"
	"slices"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

// SendNotification delivers one notice to one URL. It names the URL by ID, so the secret stays out of the queue.
type SendNotification struct {
	URL     string                      `json:"url"`
	Kind    string                      `json:"kind"`
	Message clients.NotificationMessage `json:"message"`
}

// sendNotification stores a failure on the URL, and a delivery clears it. Only a service that is unavailable gets a
// new attempt, because a service that refuses the message refuses it again.
func (s *ActivityService) sendNotification(ctx context.Context, job SendNotification) error {
	row, err := s.activity.NotificationURL(ctx, job.URL)
	if errors.Is(err, domain.ErrURLNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	allowed, err := s.mayStillSend(ctx, row, job.Kind)
	if err != nil || !allowed {
		return err
	}
	err = s.send(ctx, row, job.Message)
	if errors.Is(err, clients.ErrRejected) || errors.Is(err, clients.ErrInvalidURL) {
		return nil
	}
	return err
}

// mayStillSend checks the URL still subscribes to kind and its owner may still hold it: a requester
// demoted or a kind removed since the send was queued drops the send.
func (s *ActivityService) mayStillSend(ctx context.Context, row models.NotificationURLRow, kind string) (bool, error) {
	kinds, err := row.KindList()
	if err != nil || !slices.Contains(kinds, kind) {
		return false, err
	}
	owner, err := s.users.User(ctx, domain.UserID(row.UserID))
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !owner.Disabled && mayHold(owner.IsAdmin(), kind), nil
}
