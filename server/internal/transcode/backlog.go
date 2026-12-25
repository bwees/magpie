package transcode

import (
	"context"
	"slices"
	"time"

	"magpie/internal/domain"
	"magpie/internal/transcode/api"
	"magpie/internal/transcode/api/agentproto"

	"github.com/bwees/gusset"
)

const (
	sweepAttempts = 5
	sweepTimeout  = 10 * time.Minute
	// A sweep evaluates this many files per job, then pauses before the next batch so a large library
	// doesn't hold the database.
	sweepBatch = 50
	sweepPause = 2 * time.Second
)

// sweepOnce drops a sweep while an equal one waits.
var sweepOnce = gusset.EnqueueOptions{Unique: true}

// SweepBacklog evaluates one batch of eligible files, in media file order, then queues the next batch.
type SweepBacklog struct {
	// Reason, when set, evaluates only files skipped for that reason.
	Reason api.SkipReason     `json:"reason"`
	After  domain.MediaFileID `json:"after"`
}

// RequestSweep queues a re-evaluation of every eligible file against the current policy.
func (s *JobService) RequestSweep(ctx context.Context) error {
	return s.deps.Queue.Enqueue(ctx, SweepBacklog{}, sweepOnce)
}

// SweepBacklog evaluates one batch of the sweep. A shutdown stops it between files; the job runs
// again later and the files already evaluated are no-ops.
func (s *JobService) SweepBacklog(ctx context.Context, job SweepBacklog) error {
	policy, err := policyKey.Get(ctx, s.deps.Store)
	if err != nil {
		return err
	}
	q := s.deps.DB.Conn(ctx).Where("media_file_id > ?", job.After).Order("media_file_id").Limit(sweepBatch)
	if job.Reason != "" {
		q = q.Where("media_file_id IN (?)", s.deps.DB.Conn(ctx).Model(&skipRow{}).Select("media_file_id").Where("reason = ?", job.Reason))
	}
	var batch []eligibleFileRow
	if err := q.Find(&batch).Error; err != nil {
		return err
	}
	for _, eligible := range batch {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.deps.DB.Write(ctx, func(ctx context.Context) error { return s.evaluate(ctx, eligible, policy) }); err != nil {
			return err
		}
	}
	if len(batch) < sweepBatch {
		return nil
	}
	next := SweepBacklog{Reason: job.Reason, After: batch[len(batch)-1].MediaFileID}
	return s.deps.Queue.Enqueue(ctx, next, gusset.EnqueueOptions{Delay: sweepPause, Unique: true})
}

// liftsNoCapableAgent reports whether a newly passed capability is one a transcode target needs.
func liftsNoCapableAgent(passed []agentproto.Capability) bool {
	return slices.ContainsFunc(passed, func(c agentproto.Capability) bool {
		for _, target := range targetVideos {
			if target.needs == c {
				return true
			}
		}
		return false
	})
}

// Policy is the current transcode policy.
func (s *JobService) Policy(ctx context.Context) (Policy, error) {
	return policyKey.Get(ctx, s.deps.Store)
}

// UpdatePolicy stores the policy. A change that decides files differently, or turning transcoding back
// on, sweeps the backlog.
func (s *JobService) UpdatePolicy(ctx context.Context, updated Policy) error {
	if err := updated.validate(); err != nil {
		return err
	}
	return s.deps.DB.Write(ctx, func(ctx context.Context) error {
		current, err := policyKey.Get(ctx, s.deps.Store)
		if err != nil {
			return err
		}
		if err := policyKey.Set(ctx, s.deps.Store, updated); err != nil {
			return err
		}
		s.kickAfterCommit(ctx)
		if current.Hash() == updated.Hash() && (current.Enabled || !updated.Enabled) {
			return nil
		}
		return s.deps.Queue.Enqueue(ctx, SweepBacklog{}, sweepOnce)
	})
}

// BacklogSummary is the transcode backlog: queued jobs of scanned or migrated files, the eligible files
// and how many were skipped, per reason.
type BacklogSummary struct {
	Backlog  int
	Eligible int
	Skipped  map[api.SkipReason]int
}

func (s *JobService) Backlog(ctx context.Context) (BacklogSummary, error) {
	conn := s.deps.DB.Conn(ctx)
	var backlog, eligible int64
	err := conn.Model(&jobRow{}).Where("state = ? AND kind = ? AND origin <> ?", api.StateQueued, api.JobKindTranscode, domain.OriginDownload).
		Count(&backlog).Error
	if err != nil {
		return BacklogSummary{}, err
	}
	if err := conn.Model(&eligibleFileRow{}).Count(&eligible).Error; err != nil {
		return BacklogSummary{}, err
	}
	skipped, err := skipCounts(conn)
	return BacklogSummary{Backlog: int(backlog), Eligible: int(eligible), Skipped: skipped}, err
}
