package repositories

import (
	"context"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

// NoAgents is the ExcludedAgents of a job that every agent may get.
const NoAgents = "[]"

// RetryableStates are the states from which an admin may queue a job again or dismiss it.
var RetryableStates = []domain.JobState{domain.JobStateFailed, domain.JobStateNotWorthIt}

// unassigned frees a job from its agent and device.
var unassigned = []ant.Assignment{
	ant.Set(&models.Jobs.AgentID, nil),
	ant.Set(&models.Jobs.DeviceID, nil),
	ant.Set(&models.Jobs.OfferedAt, nil),
	ant.Set(&models.Jobs.LeaseExpiresAt, nil),
	ant.Set(&models.Jobs.Prefetch, false),
}

// noOutput forgets what an attempt made.
var noOutput = []ant.Assignment{
	ant.Set(&models.Jobs.Progress, 0),
	ant.Set(&models.Jobs.Result, nil),
	ant.Set(&models.Jobs.OutputSHA256, ""),
	ant.Set(&models.Jobs.OutputSize, 0),
}

// move applies changes to a job that is in one of from, and reports whether it was. The methods below do the same.
func (r *TranscodeRepository) move(ctx context.Context, id domain.JobID, from []domain.JobState, now time.Time, changes ...ant.Assignment) (bool, error) {
	moved, err := database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.ID, id), ant.In(&models.Jobs.State, from...)).
		Update(ctx, append(changes, ant.Set(&models.Jobs.UpdatedAt, now))...)
	return moved > 0, err
}

// ReplanJob moves a queued job to the target and the cap of plan.
func (r *TranscodeRepository) ReplanJob(ctx context.Context, id domain.JobID, plan domain.JobPlan, now time.Time) error {
	return only(r.move(ctx, id, []domain.JobState{domain.JobStateQueued}, now,
		ant.Set(&models.Jobs.TargetCodec, plan.TargetCodec),
		ant.Set(&models.Jobs.MaxRateKbps, plan.MaxRateKbps),
		ant.Set(&models.Jobs.HDR10, plan.HDR10),
		ant.Set(&models.Jobs.PolicyHash, plan.PolicyHash),
	))
}

// OfferJob offers the queued job to the agent and device of row, with the spec and the source of row.
func (r *TranscodeRepository) OfferJob(ctx context.Context, row models.JobRow, now time.Time) (bool, error) {
	return r.move(ctx, row.ID, []domain.JobState{domain.JobStateQueued}, now,
		ant.Set(&models.Jobs.State, domain.JobStateOffered),
		ant.Set(&models.Jobs.OfferedAt, &now),
		ant.Set(&models.Jobs.AgentID, row.AgentID),
		ant.Set(&models.Jobs.DeviceID, row.DeviceID),
		ant.Set(&models.Jobs.LeaseExpiresAt, row.LeaseExpiresAt),
		ant.Set(&models.Jobs.Prefetch, row.Prefetch),
		ant.Set(&models.Jobs.Spec, row.Spec),
		ant.Set(&models.Jobs.SourceETag, row.SourceETag),
		ant.Set(&models.Jobs.TransferETag, row.TransferETag),
		ant.Set(&models.Jobs.SourceSize, row.SourceSize),
		ant.Set(&models.Jobs.StagingPath, row.StagingPath),
	)
}

func (r *TranscodeRepository) RequeueOffer(ctx context.Context, id domain.JobID, now time.Time) error {
	return only(r.requeueOffer(ctx, id, now))
}

// RequeueOfferAwayFrom keeps the job away from the agent until a time.
func (r *TranscodeRepository) RequeueOfferAwayFrom(ctx context.Context, id domain.JobID, agent domain.AgentID, until, now time.Time) error {
	return only(r.requeueOffer(ctx, id, now, ant.Set(&models.Jobs.AvoidAgentID, &agent), ant.Set(&models.Jobs.AvoidUntil, &until)))
}

func (r *TranscodeRepository) requeueOffer(ctx context.Context, id domain.JobID, now time.Time, changes ...ant.Assignment) (bool, error) {
	return r.move(ctx, id, []domain.JobState{domain.JobStateOffered}, now,
		slices.Concat(unassigned, changes, []ant.Assignment{ant.Set(&models.Jobs.State, domain.JobStateQueued)})...)
}

func (r *TranscodeRepository) LeaseJob(ctx context.Context, id domain.JobID, until, now time.Time) (bool, error) {
	return r.move(ctx, id, []domain.JobState{domain.JobStateOffered}, now,
		ant.Set(&models.Jobs.State, domain.JobStateLeased),
		ant.Set(&models.Jobs.LeaseExpiresAt, &until),
		ant.Set(&models.Jobs.OfferedAt, nil),
		ant.Set(&models.Jobs.Progress, 0),
	)
}

// RecordProgress extends the lease of a job that an agent reports.
func (r *TranscodeRepository) RecordProgress(ctx context.Context, id domain.JobID, state domain.JobState, progress float64, lease, now time.Time) error {
	return only(r.move(ctx, id, AgentHeld, now,
		ant.Set(&models.Jobs.State, state),
		ant.Set(&models.Jobs.Progress, progress),
		ant.Set(&models.Jobs.LeaseExpiresAt, &lease),
	))
}

func (r *TranscodeRepository) EndPrefetch(ctx context.Context, id domain.JobID, now time.Time) error {
	return only(r.move(ctx, id, AgentHeld, now, ant.Set(&models.Jobs.Prefetch, false)))
}

// RecordUpload stores the digest of an upload, and reports whether the agent holds the job.
func (r *TranscodeRepository) RecordUpload(ctx context.Context, id domain.JobID, agent domain.AgentID, sha256 string, size int64, now time.Time) (bool, error) {
	updated, err := database.Tables(ctx, r.db).Jobs.
		Where(ant.Eq(&models.Jobs.ID, id), ant.Eq(&models.Jobs.AgentID, &agent), ant.In(&models.Jobs.State, AgentHeld...)).
		Update(ctx, ant.Set(&models.Jobs.OutputSHA256, sha256), ant.Set(&models.Jobs.OutputSize, size), ant.Set(&models.Jobs.UpdatedAt, now))
	return updated > 0, err
}

// VerifyJob hands an uploaded job to the checks of the server.
func (r *TranscodeRepository) VerifyJob(ctx context.Context, id domain.JobID, result string, now time.Time) (bool, error) {
	return r.move(ctx, id, AgentHeld, now,
		ant.Set(&models.Jobs.State, domain.JobStateVerifying),
		ant.Set(&models.Jobs.Result, &result),
		ant.Set(&models.Jobs.Progress, 0),
		ant.Set(&models.Jobs.LeaseExpiresAt, nil),
		ant.Set(&models.Jobs.Prefetch, false),
	)
}

// EndNotWorthIt ends a job of which the output is not enough smaller. The job keeps its agent.
func (r *TranscodeRepository) EndNotWorthIt(ctx context.Context, row models.JobRow, result string, now time.Time) (bool, error) {
	return r.move(ctx, row.ID, AgentHeld, now,
		ant.Set(&models.Jobs.State, domain.JobStateNotWorthIt),
		ant.Set(&models.Jobs.Result, &result),
		ant.Set(&models.Jobs.FinishedAt, &now),
		ant.Set(&models.Jobs.LeaseExpiresAt, nil),
		ant.Set(&models.Jobs.Prefetch, false),
		ant.Set(&models.Jobs.LastAgentID, row.AgentID),
	)
}

// PassJob moves a job that passed the checks to VERIFIED or COMPLETED.
func (r *TranscodeRepository) PassJob(ctx context.Context, id domain.JobID, to domain.JobState, now time.Time) (bool, error) {
	changes := []ant.Assignment{ant.Set(&models.Jobs.State, to), ant.Set(&models.Jobs.Progress, 1)}
	if to == domain.JobStateCompleted {
		changes = append(changes, ant.Set(&models.Jobs.FinishedAt, &now))
	}
	return r.move(ctx, id, []domain.JobState{domain.JobStateVerifying}, now, changes...)
}

func (r *TranscodeRepository) EndSwapped(ctx context.Context, id domain.JobID, now time.Time) error {
	return only(r.move(ctx, id, []domain.JobState{domain.JobStateVerified}, now,
		ant.Set(&models.Jobs.State, domain.JobStateSwapped),
		ant.Set(&models.Jobs.Progress, 1),
		ant.Set(&models.Jobs.FinishedAt, &now),
	))
}

// FailAttempt moves the job from the state from to the state of row, with the error and the retry of row.
func (r *TranscodeRepository) FailAttempt(ctx context.Context, from domain.JobState, row models.JobRow, now time.Time) (bool, error) {
	return r.move(ctx, row.ID, []domain.JobState{from}, now, slices.Concat(unassigned, noOutput, []ant.Assignment{
		ant.Set(&models.Jobs.State, row.State),
		ant.Set(&models.Jobs.Error, row.Error),
		ant.Set(&models.Jobs.Attempt, row.Attempt),
		ant.Set(&models.Jobs.NotBefore, row.NotBefore),
		ant.Set(&models.Jobs.LastAgentID, row.LastAgentID),
		ant.Set(&models.Jobs.AvoidAgentID, row.AvoidAgentID),
		ant.Set(&models.Jobs.AvoidUntil, row.AvoidUntil),
		ant.Set(&models.Jobs.ExcludedAgents, row.ExcludedAgents),
		ant.Set(&models.Jobs.FinishedAt, row.FinishedAt),
	})...)
}

func (r *TranscodeRepository) CancelJob(ctx context.Context, id domain.JobID, reason string, now time.Time) (bool, error) {
	return r.move(ctx, id, domain.OpenStates, now, slices.Concat(unassigned, []ant.Assignment{
		ant.Set(&models.Jobs.State, domain.JobStateCancelled),
		ant.Set(&models.Jobs.Error, reason),
		ant.Set(&models.Jobs.FinishedAt, &now),
	})...)
}

// RestartJob queues a finished job again from its first attempt.
func (r *TranscodeRepository) RestartJob(ctx context.Context, id domain.JobID, now time.Time) error {
	return only(r.move(ctx, id, RetryableStates, now, slices.Concat(unassigned, noOutput, []ant.Assignment{
		ant.Set(&models.Jobs.State, domain.JobStateQueued),
		ant.Set(&models.Jobs.Attempt, 1),
		ant.Set(&models.Jobs.ExcludedAgents, NoAgents),
		ant.Set(&models.Jobs.NotBefore, nil),
		ant.Set(&models.Jobs.AvoidAgentID, nil),
		ant.Set(&models.Jobs.AvoidUntil, nil),
		ant.Set(&models.Jobs.LastAgentID, nil),
		ant.Set(&models.Jobs.Error, ""),
		ant.Set(&models.Jobs.FinishedAt, nil),
	})...))
}
