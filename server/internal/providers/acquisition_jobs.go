package providers

import (
	"context"
	"time"

	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/repositories"

	"github.com/bwees/gusset"
)

// SearchQueue queues the searches that run in the background: on title add, on release, from a sweep, or the
// fresh AUTO search after a rejection left nothing cached to fall back to.
type SearchQueue struct {
	db    *database.DB
	repo  *repositories.AcquisitionRepository
	jobs  *gusset.Jobs
	clock *gusset.Clock
}

func NewSearchQueue(d *database.DB, repo *repositories.AcquisitionRepository, jobs *gusset.Jobs, clock *gusset.Clock) *SearchQueue {
	return &SearchQueue{db: d, repo: repo, jobs: jobs, clock: clock}
}

// Add queues a search in the transaction of ctx, unless one with its key is still queued.
func (q *SearchQueue) Add(ctx context.Context, r domain.SearchRequest, delay time.Duration) error {
	claimed, err := q.repo.ClaimSearchKey(ctx, r.Key(), q.clock.Now().UTC().Add(delay))
	if err != nil || !claimed {
		return err
	}
	return q.jobs.Enqueue(ctx, r, gusset.EnqueueOptions{Delay: delay})
}

// Spread queues searches MinSweepGap apart, so no indexer gets more than one query per IndexerQueryGap.
func (q *SearchQueue) Spread(ctx context.Context, requests []domain.SearchRequest) error {
	return q.db.Write(ctx, func(ctx context.Context) error {
		for i, r := range requests {
			if err := q.Add(ctx, r, time.Duration(i)*domain.MinSweepGap); err != nil {
				return err
			}
		}
		return nil
	})
}
