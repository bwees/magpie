package services

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
)

// QueueOnCutoff makes a file eligible and runs the policy on it.
func (s *TranscodeService) QueueOnCutoff(ctx context.Context, met events.CutoffMet) error {
	eligible := models.EligibleFileRow{MediaFileID: met.File, TitleID: met.Title, Origin: met.Origin, CutoffMetAt: s.now()}
	if err := s.db.Conn(ctx).Save(&eligible).Error; err != nil {
		return err
	}
	policy, err := repositories.PolicyKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	return s.evaluate(ctx, eligible, policy)
}

// evaluate runs the policy on one eligible file. It queues a transcode, re-plans or cancels one still
// waiting in the queue, or records a skip. A skip already recorded for the same reason and policy
// publishes nothing again. Jobs an agent already holds finish under the policy they started with.
func (s *TranscodeService) evaluate(ctx context.Context, eligible models.EligibleFileRow, policy domain.TranscodePolicy) error {
	if !policy.Enabled {
		return nil
	}
	open, hasOpen, err := repositories.OpenJobFor(s.db.Conn(ctx), eligible.MediaFileID, domain.JobKindTranscode)
	if err != nil || (hasOpen && open.State != domain.JobStateQueued) {
		return err
	}
	file, err := s.library.File(ctx, eligible.MediaFileID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	facts, err := s.factsOf(ctx, eligible, file, policy)
	if err != nil {
		return err
	}
	d := policy.Decide(facts)
	switch d.Result {
	case domain.ResultSkip:
		if hasOpen {
			if err := s.cancelTx(ctx, open, ReasonPolicySkips+d.Detail); err != nil {
				return err
			}
		}
		return s.skipOnce(ctx, eligible.MediaFileID, d, policy)
	case domain.ResultQueue:
		if err := repositories.DeleteSkip(s.db.Conn(ctx), eligible.MediaFileID); err != nil {
			return err
		}
		if hasOpen {
			return replan(s.db.Conn(ctx), open, d.Plan, s.now())
		}
		return s.queueTranscode(ctx, eligible, file, d.Plan)
	}
	return nil
}

func (s *TranscodeService) factsOf(ctx context.Context, eligible models.EligibleFileRow, file domain.MediaFile, policy domain.TranscodePolicy) (domain.FileFacts, error) {
	facts := domain.FileFacts{Info: file.MediaInfo}
	var err error
	if facts.Excluded, err = repositories.ExcludedFile(s.db.Conn(ctx), eligible.TitleID, file.RootFolder); err != nil {
		return facts, err
	}
	if facts.DoneUnderPolicy, err = repositories.DoneUnderPolicy(s.db.Conn(ctx), eligible.MediaFileID, policy.Hash()); err != nil {
		return facts, err
	}
	facts.CapableAgentSeen, err = repositories.EverPassed(s.db.Conn(ctx), domain.TargetVideos[policy.TargetCodec].Needs)
	return facts, err
}

func (s *TranscodeService) skipOnce(ctx context.Context, file domain.MediaFileID, d domain.TranscodeDecision, policy domain.TranscodePolicy) error {
	existing, ok, err := repositories.SkipFor(s.db.Conn(ctx), file)
	if err != nil || (ok && existing.Reason == d.Skip && existing.PolicyHash == policy.Hash()) {
		return err
	}
	return s.skip(ctx, file, d.Skip, d.Detail, policy)
}

func (s *TranscodeService) skip(ctx context.Context, file domain.MediaFileID, reason domain.SkipReason, detail string, policy domain.TranscodePolicy) error {
	row := models.SkipRow{MediaFileID: file, Reason: reason, Detail: detail, PolicyHash: policy.Hash(), SkippedAt: s.now()}
	if err := repositories.SaveSkip(s.db.Conn(ctx), row); err != nil {
		return err
	}
	return s.events.Publish(ctx, events.TranscodeSkipped{MediaFile: file, Reason: reason, Detail: detail})
}

func (s *TranscodeService) queueTranscode(ctx context.Context, eligible models.EligibleFileRow, file domain.MediaFile, plan domain.JobPlan) error {
	now := s.now()
	row := models.JobRow{
		ID:             domain.NewID[domain.JobID](),
		Kind:           domain.JobKindTranscode,
		MediaFileID:    eligible.MediaFileID,
		TitleID:        eligible.TitleID,
		Origin:         eligible.Origin,
		State:          domain.JobStateQueued,
		Priority:       transcodePriority(eligible.Origin),
		Attempt:        1,
		TargetCodec:    plan.TargetCodec,
		MaxRateKbps:    plan.MaxRateKbps,
		HDR10:          plan.HDR10,
		PolicyHash:     plan.PolicyHash,
		ExcludedAgents: emptyAgents,
		SourceSize:     file.Size,
		QueuedAt:       now,
		UpdatedAt:      now,
	}
	if err := s.db.Conn(ctx).Create(&row).Error; err != nil {
		return err
	}
	queued := events.JobQueued{Job: row.ID, Kind: row.Kind, MediaFile: row.MediaFileID, Title: row.TitleID, Origin: row.Origin}
	if err := s.events.Publish(ctx, queued); err != nil {
		return err
	}
	s.kickAfterCommit(ctx)
	return nil
}

// replan moves a queued job onto the current policy's target and cap.
func replan(tx *gorm.DB, row models.JobRow, plan domain.JobPlan, now time.Time) error {
	if row.Plan() == plan {
		return nil
	}
	_, err := repositories.MoveJob(tx, row.ID, []domain.JobState{domain.JobStateQueued}, map[string]any{
		"target_codec": plan.TargetCodec, "max_rate_kbps": plan.MaxRateKbps, "hdr10": plan.HDR10,
		"policy_hash": plan.PolicyHash, "updated_at": now,
	})
	return err
}
