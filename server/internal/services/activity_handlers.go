package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset"
)

const (
	pruneTimes    = "@every 24h"
	pruneAttempts = 7
	// repairAttempts and sendAttempts give the other side some minutes to come back.
	repairAttempts = 5
	SendAttempts   = 5
)

func (s *ActivityService) RegisterHandlers(h *gusset.Handlers) {
	h.AnyEvent(s.record)
	h.Job(s.sendNotification, gusset.HandlerOptions{Attempts: SendAttempts})
	h.Job(s.repairPipeline, gusset.HandlerOptions{Attempts: repairAttempts})
	h.Schedule(pruneTimes, s.prune, gusset.HandlerOptions{Attempts: pruneAttempts})
}

// OnStart repairs the pipeline once per boot, so an upgrade frees the rows earlier releases left behind.
func (s *ActivityService) OnStart(ctx context.Context) error {
	return s.jobs.Enqueue(ctx, RepairPipeline{}, gusset.EnqueueOptions{Unique: true})
}

func (s *ActivityService) prune(ctx context.Context) error {
	return errors.Join(s.PruneHistory(ctx), s.PruneNotifications(ctx))
}

type eventID string

// event is one recorded message, with the ID and the time that its rows get. IDs sort in the order of the events.
type event struct {
	domain.Message
	ID string
	At time.Time
}

func (s *ActivityService) newEvent(m domain.Message) event {
	return event{Message: m, ID: string(domain.NewID[eventID]()), At: s.clock.Now().UTC()}
}

// record puts an event in the timeline, the history, the pipeline, the attention items and the notifications.
// It runs in the transaction of the publisher, so an error here also undoes the publisher's change.
func (s *ActivityService) record(ctx context.Context, published any) error {
	m, ok := published.(domain.Message)
	if !ok || !m.Recorded() {
		return nil
	}
	if err := s.rememberRefs(ctx, m); err != nil {
		return err
	}
	ev := s.newEvent(m)
	for _, step := range []func(context.Context, event) error{
		s.recordEntry, s.updatePipeline, s.updateAttention, s.notify,
	} {
		if err := step(ctx, ev); err != nil {
			return fmt.Errorf("activity: recording %s: %w", m.Type(), err)
		}
	}
	return nil
}
