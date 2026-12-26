package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

var (
	ErrJobFinished   = apperr.New(apperr.KindConflict, "job_finished", "the job has already finished")
	ErrJobNotFailed  = apperr.New(apperr.KindConflict, "job_not_failed", "only a failed or not-worth-it job can be retried or dismissed")
	ErrNotLeased     = apperr.New(apperr.KindConflict, "job_not_leased", "the job isn't leased to this agent")
	errUnknownDevice = errors.New("transcode: the agent has no such device")
)

type TranscodeService struct {
	*Base
	files    clients.FileStat
	prober   clients.MediaProber
	hub      *providers.AgentHub
	gate     *providers.TransferGate
	lifetime *providers.Lifetime
	wake     *providers.Wake
	timings  Timings
}

func NewTranscodeService(
	base *Base, files clients.FileStat, prober clients.MediaProber, hub *providers.AgentHub, gate *providers.TransferGate,
	lifetime *providers.Lifetime, wake *providers.Wake, timings Timings,
) *TranscodeService {
	return &TranscodeService{
		Base: base, files: files, prober: prober, hub: hub, gate: gate, lifetime: lifetime, wake: wake, timings: timings,
	}
}

func (s *TranscodeService) now() time.Time { return s.clock.Now().UTC() }

// clearAssignment frees a job from its agent and device.
func clearAssignment(changes map[string]any) map[string]any {
	for column, value := range map[string]any{
		"agent_id": nil, "device_id": nil, "offered_at": nil, "lease_expires_at": nil, "prefetch": false,
	} {
		changes[column] = value
	}
	return changes
}

// afterCommit runs fn in the background once the transaction of ctx commits, so a handler never waits on an agent or the disk.
func (s *TranscodeService) afterCommit(ctx context.Context, fn func(ctx context.Context)) {
	gusset.AfterCommit(ctx, func() { s.lifetime.Go(fn) })
}

func (s *TranscodeService) kickAfterCommit(ctx context.Context) {
	gusset.AfterCommit(ctx, s.wake.Kick)
}

const emptyAgents = "[]"

// QueueWhisper queues a Whisper job for the file and language unless one is already open. It runs
// ahead of every transcode.
func (s *TranscodeService) QueueWhisper(ctx context.Context, run events.RunAgentJob) error {
	if run.Kind != domain.JobKindWhisper {
		slog.WarnContext(ctx, "transcode: ignoring an agent job of an unknown kind", "kind", run.Kind, "file", run.MediaFile)
		return nil
	}
	if open, err := repositories.OpenWhisperJob(s.db.Conn(ctx), run.MediaFile, run.Language); err != nil || open {
		return err
	}
	file, err := s.library.File(ctx, run.MediaFile)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.now()
	row := models.JobRow{
		ID:             domain.NewID[domain.JobID](),
		Kind:           domain.JobKindWhisper,
		MediaFileID:    run.MediaFile,
		TitleID:        file.Title,
		Origin:         file.Origin,
		State:          domain.JobStateQueued,
		Priority:       PriorityWhisper,
		Attempt:        1,
		Language:       run.Language,
		WhisperModel:   run.Model,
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

// Accept leases an offered job to the agent that accepted it. An agent accepting a job that isn't
// offered to it any more is told to drop it.
func (s *TranscodeService) Accept(ctx context.Context, agent domain.AgentID, accept agentproto.JobAccept) error {
	var leased bool
	err := s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), accept.Job)
		if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && !offeredTo(row, agent)) {
			return nil
		}
		if err != nil {
			return err
		}
		now := s.now()
		leased, err = repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{domain.JobStateOffered}, map[string]any{
			"state": domain.JobStateLeased, "lease_expires_at": now.Add(s.timings.LeaseTTL), "offered_at": nil,
			"progress": 0, "updated_at": now,
		})
		if err != nil || !leased {
			return err
		}
		attempt := models.AttemptRow{JobID: row.ID, Attempt: row.Attempt, AgentID: agent, StartedAt: now}
		if err := s.db.Conn(ctx).Save(&attempt).Error; err != nil {
			return err
		}
		started := events.JobStarted{Job: row.ID, Kind: row.Kind, MediaFile: row.MediaFileID, Agent: agent, Attempt: row.Attempt}
		return s.events.Publish(ctx, started)
	})
	if err != nil || leased {
		return err
	}
	s.sendCancel(ctx, agent, accept.Job, "the offer is no longer open")
	return nil
}

func offeredTo(row models.JobRow, agent domain.AgentID) bool {
	return row.State == domain.JobStateOffered && row.AgentID != nil && *row.AgentID == agent
}

func heldBy(row models.JobRow, agent domain.AgentID) bool {
	return slices.Contains(repositories.AgentHeld, row.State) && row.AgentID != nil && *row.AgentID == agent
}

// Reject returns an offered job to the queue without counting an attempt. A busy device takes no offers
// until its agent's next heartbeat; for any other reason the agent isn't offered the job for a while.
func (s *TranscodeService) Reject(ctx context.Context, agent domain.AgentID, reject agentproto.JobReject) error {
	slog.InfoContext(ctx, "transcode: agent rejected a job", "agent", agent, "job", reject.Job, "reason", reject.Reason)
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), reject.Job)
		if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && !offeredTo(row, agent)) {
			return nil
		}
		if err != nil {
			return err
		}
		if reject.Reason == agentproto.RejectDeviceBusy {
			s.hub.MarkBusy(slotOf(row))
			return s.requeueOffer(ctx, row, nil)
		}
		return s.requeueOffer(ctx, row, &agent)
	})
}

// requeueOffer puts an offered job back in the queue. avoid, when set, isn't offered the job for a while.
func (s *TranscodeService) requeueOffer(ctx context.Context, row models.JobRow, avoid *domain.AgentID) error {
	now := s.now()
	changes := clearAssignment(map[string]any{"state": domain.JobStateQueued, "updated_at": now})
	if avoid != nil {
		changes["avoid_agent_id"] = *avoid
		changes["avoid_until"] = now.Add(s.timings.AvoidAgent)
	}
	if _, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{domain.JobStateOffered}, changes); err != nil {
		return err
	}
	s.kickAfterCommit(ctx)
	return nil
}

// Heartbeat extends the lease of every job the agent reports and records its stage and progress. A job
// the agent holds without a lease is cancelled on the agent. Its busy devices take offers again.
func (s *TranscodeService) Heartbeat(ctx context.Context, agent domain.AgentID, heartbeat agentproto.Heartbeat) error {
	var progressed []events.JobProgressed
	var strays []domain.JobID
	err := s.db.Write(ctx, func(ctx context.Context) error {
		progressed, strays = nil, nil
		now := s.now()
		for _, held := range heartbeat.Jobs {
			row, err := repositories.JobIn(s.db.Conn(ctx), held.Job)
			if errors.Is(err, repositories.ErrJobNotFound) {
				strays = append(strays, held.Job)
				continue
			}
			if err != nil {
				return err
			}
			state, known := StageStates[held.Stage]
			if !known || !heldBy(row, agent) {
				if !finishing(row, agent) {
					strays = append(strays, held.Job)
				}
				continue
			}
			_, err = repositories.MoveJob(s.db.Conn(ctx), row.ID, repositories.AgentHeld, map[string]any{
				"state": state, "progress": held.Progress, "lease_expires_at": now.Add(s.timings.LeaseTTL), "updated_at": now,
			})
			if err != nil {
				return err
			}
			progressed = append(progressed, events.JobProgressed{
				Job: row.ID, MediaFile: row.MediaFileID, Stage: state, Progress: held.Progress, Speed: held.Speed, ETA: domain.Duration(held.ETA),
				Prefetched: row.Prefetch,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.hub.ClearBusy(agent)
	for _, p := range progressed {
		if p.Stage == domain.JobStateUploading {
			s.gate.Release(providers.TransferHolder{Job: p.Job, Direction: providers.DirectionSource})
		}
		if err := s.events.Publish(ctx, p); err != nil {
			slog.WarnContext(ctx, "transcode: publishing job progress", "job", p.Job, "error", err)
		}
	}
	for _, job := range strays {
		s.sendCancel(ctx, agent, job, "the job isn't leased to this agent")
	}
	return nil
}

// finishing is a job the agent handed back that the server is still checking; its last heartbeat may
// cross the result on the wire.
func finishing(row models.JobRow, agent domain.AgentID) bool {
	return (row.State == domain.JobStateVerifying || row.State == domain.JobStateVerified) && row.AgentID != nil && *row.AgentID == agent
}

// Result ends the agent's part of a job. An uploaded output is queued for the server's checks; a
// failed attempt is retried or ends the job.
func (s *TranscodeService) Result(ctx context.Context, agent domain.AgentID, result agentproto.JobResult) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), result.Job)
		if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && !heldBy(row, agent)) {
			slog.WarnContext(ctx, "transcode: ignoring a result for a job the agent doesn't hold", "agent", agent, "job", result.Job)
			return nil
		}
		if err != nil {
			return err
		}
		switch result.Outcome {
		case agentproto.OutcomeUploaded:
			return s.uploaded(ctx, row, result)
		case agentproto.OutcomeNotWorthIt:
			return s.notWorthIt(ctx, row, result)
		default:
			return s.failAttempt(ctx, row, agentFailure(result))
		}
	})
}

func (s *TranscodeService) uploaded(ctx context.Context, row models.JobRow, result agentproto.JobResult) error {
	if row.Kind == domain.JobKindTranscode {
		if f, ok := judge(result.Verify); !ok {
			return s.failAttempt(ctx, row, f)
		}
	}
	if row.OutputSHA256 == "" {
		return s.failAttempt(ctx, row, retryable(ReasonUploadMissing))
	}
	encoded, err := repositories.EncodeJSON(result)
	if err != nil {
		return err
	}
	now := s.now()
	moved, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, repositories.AgentHeld, map[string]any{
		"state": domain.JobStateVerifying, "result": encoded, "progress": 0, "lease_expires_at": nil, "prefetch": false, "updated_at": now,
	})
	if err != nil || !moved {
		return err
	}
	if err := repositories.EndAttempt(s.db.Conn(ctx), row, domain.OutcomeUploaded, "", now); err != nil {
		return err
	}
	if err := s.jobs.Enqueue(ctx, VerifyUpload{Job: row.ID}); err != nil {
		return err
	}
	s.kickAfterCommit(ctx)
	gusset.AfterCommit(ctx, func() { s.gate.ReleaseJob(row.ID) })
	return nil
}

func (s *TranscodeService) notWorthIt(ctx context.Context, row models.JobRow, result agentproto.JobResult) error {
	encoded, err := repositories.EncodeJSON(result)
	if err != nil {
		return err
	}
	now := s.now()
	moved, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, repositories.AgentHeld, map[string]any{
		"state": domain.JobStateNotWorthIt, "result": encoded, "finished_at": now, "updated_at": now, "lease_expires_at": nil,
		"prefetch": false, "last_agent_id": row.AgentID,
	})
	if err != nil || !moved {
		return err
	}
	if err := repositories.EndAttempt(s.db.Conn(ctx), row, domain.OutcomeNotWorthIt, result.Error, now); err != nil {
		return err
	}
	policy, err := repositories.PolicyKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	detail := result.Error
	if detail == "" {
		detail = "The output wasn't enough smaller than the source"
	}
	if err := s.skip(ctx, row.MediaFileID, domain.SkipNotWorthIt, detail, policy); err != nil {
		return err
	}
	s.cleanUpAfterCommit(ctx, row, nil)
	return nil
}

// failAttempt ends the current attempt. A retryable failure queues the next attempt after a backoff,
// or away from the agent after a lost lease; the last attempt or a final failure fails the job.
func (s *TranscodeService) failAttempt(ctx context.Context, row models.JobRow, f failure) error {
	now := s.now()
	if err := repositories.EndAttempt(s.db.Conn(ctx), row, f.outcome, f.reason, now); err != nil {
		return err
	}
	last := row.Attempt >= MaxAttempts || !f.retryable
	changes := clearAssignment(map[string]any{
		"error": f.reason, "progress": 0, "updated_at": now, "result": nil, "output_sha256": "", "output_size": 0,
	})
	if row.AgentID != nil {
		changes["last_agent_id"] = *row.AgentID
	}
	switch {
	case last:
		changes["state"] = domain.JobStateFailed
		changes["finished_at"] = now
	case f.leaseLost:
		changes["state"] = domain.JobStateQueued
		changes["attempt"] = row.Attempt + 1
		changes["avoid_agent_id"] = row.AgentID
		changes["avoid_until"] = now.Add(s.timings.AvoidAgent)
	case f.crashed:
		changes["state"] = domain.JobStateQueued
		changes["attempt"] = row.Attempt + 1
	default:
		changes["state"] = domain.JobStateQueued
		changes["attempt"] = row.Attempt + 1
		changes["not_before"] = now.Add(backoffAfter(row.Attempt))
	}
	if row.AgentID != nil && !last {
		excluded, err := s.excludeRepeatOffender(ctx, row, f.crashed)
		if err != nil {
			return err
		}
		changes["excluded_agents"] = excluded
	}
	moved, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{row.State}, changes)
	if err != nil || !moved {
		return err
	}
	failed := events.JobFailed{Job: row.ID, Kind: row.Kind, MediaFile: row.MediaFileID, Reason: f.reason, Final: last, Language: row.Language}
	if err := s.events.Publish(ctx, failed); err != nil {
		return err
	}
	s.cleanUpAfterCommit(ctx, row, nil)
	return nil
}

// excludeRepeatOffender adds the job's agent to its exclusions once it has failed the job twice, or at
// once when its ffmpeg crashed.
func (s *TranscodeService) excludeRepeatOffender(ctx context.Context, row models.JobRow, crashed bool) (string, error) {
	excluded, err := row.Excluded()
	if err != nil {
		return "", err
	}
	failures, err := repositories.FailuresOn(s.db.Conn(ctx), row.ID, *row.AgentID)
	if err != nil {
		return "", err
	}
	if (crashed || failures >= FailuresBeforeExclusion) && !slices.Contains(excluded, *row.AgentID) {
		excluded = append(excluded, *row.AgentID)
	}
	encoded, err := json.Marshal(excluded)
	return string(encoded), err
}

// cleanUpAfterCommit frees what a job that left an agent held: its transfer slots, its staged output and,
// when cancel is set, the agent's copy of the job.
func (s *TranscodeService) cleanUpAfterCommit(ctx context.Context, row models.JobRow, cancel *agentproto.Cancel) {
	s.kickAfterCommit(ctx)
	s.afterCommit(ctx, func(ctx context.Context) {
		s.gate.ReleaseJob(row.ID)
		if cancel != nil && row.AgentID != nil {
			s.sendCancel(ctx, *row.AgentID, cancel.Job, cancel.Reason)
		}
		removeStaged(ctx, row.StagingPath)
	})
}

func removeStaged(ctx context.Context, path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.WarnContext(ctx, "transcode: removing a staged output", "path", path, "error", err)
	}
}

func (s *TranscodeService) sendCancel(ctx context.Context, agent domain.AgentID, job domain.JobID, reason string) {
	err := s.hub.Send(ctx, agent, agentproto.TypeCancel, agentproto.Cancel{Job: job, Reason: reason})
	if err != nil && !errors.Is(err, providers.ErrAgentNotConnected) {
		slog.WarnContext(ctx, "transcode: sending cancel", "agent", agent, "job", job, "error", err)
	}
}

// Cancel stops an unfinished job: the agent drops it and its staged output is removed. Subtitles waits
// for a reply to every Whisper job it asked for, so a cancelled one ends as a final JobFailed.
func (s *TranscodeService) Cancel(ctx context.Context, id domain.JobID, reason string) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		if !slices.Contains(domain.OpenStates, row.State) {
			return ErrJobFinished
		}
		if err := s.cancelTx(ctx, row, reason); err != nil || row.Kind != domain.JobKindWhisper {
			return err
		}
		failed := events.JobFailed{Job: row.ID, Kind: row.Kind, MediaFile: row.MediaFileID, Reason: reason, Final: true, Language: row.Language}
		return s.events.Publish(ctx, failed)
	})
}

func (s *TranscodeService) cancelTx(ctx context.Context, row models.JobRow, reason string) error {
	now := s.now()
	moved, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, domain.OpenStates, clearAssignment(map[string]any{
		"state": domain.JobStateCancelled, "error": reason, "finished_at": now, "updated_at": now,
	}))
	if err != nil || !moved {
		return err
	}
	if slices.Contains(repositories.AgentHeld, row.State) {
		if err := repositories.EndAttempt(s.db.Conn(ctx), row, domain.OutcomeCancelled, reason, now); err != nil {
			return err
		}
	}
	if row.Kind == domain.JobKindTranscode {
		cancelled := events.JobCancelled{Job: row.ID, MediaFile: row.MediaFileID, Reason: reason}
		if err := s.events.Publish(ctx, cancelled); err != nil {
			return err
		}
	}
	var cancel *agentproto.Cancel
	if slices.Contains(repositories.SlotStates, row.State) {
		cancel = &agentproto.Cancel{Job: row.ID, Reason: reason}
	}
	s.cleanUpAfterCommit(ctx, row, cancel)
	return nil
}

// CancelForFile cancels every unfinished job of a file that left the library.
func (s *TranscodeService) CancelForFile(ctx context.Context, file domain.MediaFileID, reason string) error {
	if err := s.db.Conn(ctx).Where("media_file_id = ?", file).Delete(&models.EligibleFileRow{}).Error; err != nil {
		return err
	}
	if err := repositories.DeleteSkip(s.db.Conn(ctx), file); err != nil {
		return err
	}
	rows, err := repositories.OpenJobsWhere(s.db.Conn(ctx), "media_file_id = ?", file)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.cancelTx(ctx, row, reason); err != nil {
			return err
		}
	}
	return nil
}

// CancelForTitle cancels the jobs of every file of a removed title and drops its exclusion.
func (s *TranscodeService) CancelForTitle(ctx context.Context, title domain.TitleID) error {
	files := s.db.Conn(ctx).Model(&models.EligibleFileRow{}).Select("media_file_id").Where("title_id = ?", title)
	if err := s.db.Conn(ctx).Where("media_file_id IN (?)", files).Delete(&models.SkipRow{}).Error; err != nil {
		return err
	}
	if err := s.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.EligibleFileRow{}).Error; err != nil {
		return err
	}
	if err := s.db.Conn(ctx).Where("scope = ? AND ref = ?", domain.ExcludeTitle, title).Delete(&models.ExclusionRow{}).Error; err != nil {
		return err
	}
	rows, err := repositories.OpenJobsWhere(s.db.Conn(ctx), "title_id = ?", title)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.cancelTx(ctx, row, ReasonTitleRemoved); err != nil {
			return err
		}
	}
	return nil
}

var retryableStates = []domain.JobState{domain.JobStateFailed, domain.JobStateNotWorthIt}

// Dismiss deletes a failed or not-worth-it job. A not-worth-it file keeps its skip.
func (s *TranscodeService) Dismiss(ctx context.Context, id domain.JobID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		if !slices.Contains(retryableStates, row.State) {
			return ErrJobNotFailed
		}
		if err := s.db.Conn(ctx).Where("job_id = ?", id).Delete(&models.AttemptRow{}).Error; err != nil {
			return err
		}
		return s.db.Conn(ctx).Where("id = ? AND state IN ?", id, retryableStates).Delete(&models.JobRow{}).Error
	})
}

// Retry queues a failed or not-worth-it job again from its first attempt and forgets its skip.
func (s *TranscodeService) Retry(ctx context.Context, id domain.JobID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.JobIn(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		if !slices.Contains(retryableStates, row.State) {
			return ErrJobNotFailed
		}
		if err := s.db.Conn(ctx).Where("job_id = ?", id).Delete(&models.AttemptRow{}).Error; err != nil {
			return err
		}
		if row.Kind == domain.JobKindTranscode {
			if err := s.db.Conn(ctx).Where("media_file_id = ?", row.MediaFileID).Delete(&models.SkipRow{}).Error; err != nil {
				return err
			}
		}
		_, err = repositories.MoveJob(s.db.Conn(ctx), id, retryableStates, clearAssignment(map[string]any{
			"state": domain.JobStateQueued, "attempt": 1, "excluded_agents": emptyAgents, "not_before": nil,
			"avoid_agent_id": nil, "avoid_until": nil, "last_agent_id": nil, "error": "", "finished_at": nil,
			"progress": 0, "result": nil, "output_sha256": "", "output_size": 0, "updated_at": s.now(),
		}))
		if err != nil {
			return err
		}
		s.kickAfterCommit(ctx)
		return nil
	})
}

// Swapped marks the file's verified job SWAPPED once Library swapped the output in.
func (s *TranscodeService) Swapped(ctx context.Context, transcoded events.FileTranscoded) error {
	if err := s.db.Conn(ctx).Where("media_file_id = ?", transcoded.MediaFile).Delete(&models.EligibleFileRow{}).Error; err != nil {
		return err
	}
	var rows []models.JobRow
	err := s.db.Conn(ctx).Where("media_file_id = ? AND kind = ? AND state = ?", transcoded.MediaFile, domain.JobKindTranscode, domain.JobStateVerified).Find(&rows).Error
	if err != nil {
		return err
	}
	now := s.now()
	for _, row := range rows {
		if _, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{domain.JobStateVerified}, map[string]any{
			"state": domain.JobStateSwapped, "progress": 1, "finished_at": now, "updated_at": now,
		}); err != nil {
			return err
		}
		if err := repositories.EndAttempt(s.db.Conn(ctx), row, domain.OutcomeSwapped, "", now); err != nil {
			return err
		}
		s.afterCommit(ctx, func(ctx context.Context) { removeStaged(ctx, row.StagingPath) })
	}
	return nil
}

// swapRetryable are the rejections a new attempt can fix.
var swapRetryable = []events.SwapRejectReason{events.SwapHashMismatch, events.SwapProbeFailed}

// SwapRejected fails the attempt Library refused to swap in. A changed or missing source ends the job;
// a new CutoffMet queues the file again.
func (s *TranscodeService) SwapRejected(ctx context.Context, rejected events.TranscodeSwapRejected) error {
	row, err := repositories.JobIn(s.db.Conn(ctx), rejected.Job)
	if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && row.State != domain.JobStateVerified) {
		return nil
	}
	if err != nil {
		return err
	}
	reason := "Library refused the swap: " + string(rejected.Reason)
	f := final(reason)
	if slices.Contains(swapRetryable, rejected.Reason) {
		f = retryable(reason)
	}
	return s.failAttempt(ctx, row, f)
}

// LeasedJob returns a job leased to the agent, for its byte endpoints. A job still offered to it counts:
// the agent starts fetching as it sends its accept, which may not have been handled yet.
func (s *TranscodeService) LeasedJob(ctx context.Context, agent domain.AgentID, id domain.JobID) (models.JobRow, error) {
	row, err := repositories.JobIn(s.db.Conn(ctx), id)
	if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && !heldBy(row, agent) && !offeredTo(row, agent)) {
		return models.JobRow{}, ErrNotLeased
	}
	return row, err
}

// RecordUpload stores the digest of a completed upload, which the agent's result must name.
func (s *TranscodeService) RecordUpload(ctx context.Context, agent domain.AgentID, id domain.JobID, sha256 string, size int64) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		result := s.db.Conn(ctx).Model(&models.JobRow{}).Where("id = ? AND agent_id = ? AND state IN ?", id, agent, repositories.AgentHeld).
			Updates(map[string]any{"output_sha256": sha256, "output_size": size, "updated_at": s.now()})
		if result.Error == nil && result.RowsAffected == 0 {
			return ErrNotLeased
		}
		return result.Error
	})
}

// throughputWeight is how much one transfer moves an agent's average link speed.
const throughputWeight = 0.3

// ObserveTransfer folds one transfer's speed into the agent's average.
func (s *TranscodeService) ObserveTransfer(ctx context.Context, agent domain.AgentID, bytes int64, took time.Duration) error {
	if bytes <= 0 || took <= 0 {
		return nil
	}
	sample := float64(bytes) / took.Seconds()
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.agents.Row(ctx, agent)
		if err != nil {
			return err
		}
		next := sample
		if row.ThroughputBps > 0 {
			next = throughputWeight*sample + (1-throughputWeight)*float64(row.ThroughputBps)
		}
		return s.db.Conn(ctx).Model(&models.AgentRow{}).Where("id = ?", agent).Update("throughput_bps", int64(next)).Error
	})
}

// SavedBytes is what each agent's swapped transcodes saved.
func (s *TranscodeService) SavedBytes(ctx context.Context) (map[domain.AgentID]int64, error) {
	var rows []struct {
		AgentID domain.AgentID
		Saved   int64
	}
	err := s.db.Conn(ctx).Model(&models.JobRow{}).Select("agent_id, SUM(source_size - output_size) AS saved").
		Where("state = ? AND agent_id IS NOT NULL", domain.JobStateSwapped).Group("agent_id").Scan(&rows).Error
	saved := map[domain.AgentID]int64{}
	for _, row := range rows {
		saved[row.AgentID] = row.Saved
	}
	return saved, err
}

// TransferMode is the agent's effective transfer mode.
func (s *TranscodeService) TransferMode(ctx context.Context, agent domain.AgentID) (domain.TransferMode, error) {
	row, err := s.agents.Row(ctx, agent)
	if err != nil {
		return "", err
	}
	if row.ModeOverride != nil {
		return domain.TransferMode(*row.ModeOverride), nil
	}
	return domain.TransferMode(row.ReportedMode), nil
}

// TransferCap is the server-wide limit on concurrent transfers.
func (s *TranscodeService) TransferCap(ctx context.Context) (int, error) {
	current, err := agentSettingsKey.Get(ctx, s.settings)
	return current.TransferCap, err
}

// SourceOf is where a job's source and staged output live.
func (s *TranscodeService) SourceOf(ctx context.Context, row models.JobRow) (domain.ProcessingSource, error) {
	return s.library.SourceForProcessing(ctx, row.MediaFileID)
}

func (s *TranscodeService) SourceInfo(source domain.ProcessingSource) (clients.TranscodeFileInfo, error) {
	return s.files.Stat(source.Path)
}

// stagedExtensions is the file type each kind of job uploads.
var stagedExtensions = map[domain.JobKind]string{
	domain.JobKindTranscode: ".mkv",
	domain.JobKindWhisper:   ".srt",
}

func stagedName(job domain.JobID, kind domain.JobKind) string {
	return fmt.Sprintf("%s%s", job, stagedExtensions[kind])
}

func StagedPath(stagingDir string, job domain.JobID, kind domain.JobKind) string {
	return filepath.Join(stagingDir, stagedName(job, kind))
}
