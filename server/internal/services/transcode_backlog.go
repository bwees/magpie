package services

import (
	"context"
	"slices"
	"time"

	"magpie/internal/domain"
	"magpie/internal/repositories"

	"github.com/bwees/gusset"
)

const (
	sweepAttempts = 5
	sweepTimeout  = 10 * time.Minute
	// A sweep evaluates this many files per job, then pauses before the next batch so a large library
	// doesn't hold the database.
	SweepBatch = 50
	SweepPause = 2 * time.Second
)

// sweepOnce drops a sweep while an equal one waits.
var sweepOnce = gusset.EnqueueOptions{Unique: true}

// SweepBacklog evaluates one batch of eligible files, in media file order, then queues the next batch.
type SweepBacklog struct {
	// Reason, when set, evaluates only files skipped for that reason.
	Reason domain.SkipReason  `json:"reason"`
	After  domain.MediaFileID `json:"after"`
}

// RequestSweep queues a re-evaluation of every eligible file against the current policy.
func (s *TranscodeService) RequestSweep(ctx context.Context) error {
	return s.jobs.Enqueue(ctx, SweepBacklog{}, sweepOnce)
}

// SweepBacklog evaluates one batch of the sweep. A shutdown stops it between files; the job runs
// again later and the files already evaluated are no-ops.
func (s *TranscodeService) SweepBacklog(ctx context.Context, job SweepBacklog) error {
	policy, err := repositories.PolicyKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	batch, err := s.transcodes.EligibleAfter(ctx, job.After, job.Reason, SweepBatch)
	if err != nil {
		return err
	}
	for _, eligible := range batch {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.db.Write(ctx, func(ctx context.Context) error { return s.evaluate(ctx, eligible, policy) }); err != nil {
			return err
		}
	}
	if len(batch) < SweepBatch {
		return nil
	}
	next := SweepBacklog{Reason: job.Reason, After: batch[len(batch)-1].MediaFileID}
	return s.jobs.Enqueue(ctx, next, gusset.EnqueueOptions{Delay: SweepPause, Unique: true})
}

// liftsNoCapableAgent reports whether a newly passed capability is one a transcode target needs.
func liftsNoCapableAgent(passed []domain.Capability) bool {
	return slices.ContainsFunc(passed, func(c domain.Capability) bool {
		for _, target := range domain.TargetVideos {
			if target.Needs == c {
				return true
			}
		}
		return false
	})
}

// Policy is the current transcode policy.
func (s *TranscodeService) Policy(ctx context.Context) (domain.TranscodePolicy, error) {
	return repositories.PolicyKey.Get(ctx, s.settings)
}

// UpdatePolicy stores the policy. A change that decides files differently, or turning transcoding back
// on, sweeps the backlog.
func (s *TranscodeService) UpdatePolicy(ctx context.Context, updated domain.TranscodePolicy) error {
	if err := updated.Validate(); err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		current, err := repositories.PolicyKey.Get(ctx, s.settings)
		if err != nil {
			return err
		}
		if err := repositories.PolicyKey.Set(ctx, s.settings, updated); err != nil {
			return err
		}
		s.kickAfterCommit(ctx)
		if current.Hash() == updated.Hash() && (current.Enabled || !updated.Enabled) {
			return nil
		}
		return s.jobs.Enqueue(ctx, SweepBacklog{}, sweepOnce)
	})
}

// BacklogSummary is the transcode backlog: queued jobs of scanned or migrated files, the eligible files
// and how many were skipped, per reason.
type BacklogSummary struct {
	Backlog  int
	Eligible int
	Skipped  map[domain.SkipReason]int
}

func (s *TranscodeService) Backlog(ctx context.Context) (BacklogSummary, error) {
	backlog, err := s.transcodes.BacklogCount(ctx)
	if err != nil {
		return BacklogSummary{}, err
	}
	eligible, err := s.transcodes.EligibleCount(ctx)
	if err != nil {
		return BacklogSummary{}, err
	}
	skipped, err := s.transcodes.SkipCounts(ctx)
	return BacklogSummary{Backlog: int(backlog), Eligible: int(eligible), Skipped: skipped}, err
}
