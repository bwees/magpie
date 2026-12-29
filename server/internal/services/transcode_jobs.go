package services

import (
	"fmt"
	"math"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

// MaxAttempts is how many times a job runs before it fails for good.
const MaxAttempts = 3

// RetryBackoff is the wait before the next attempt after a failed one, indexed by the failed attempt.
var RetryBackoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

func backoffAfter(attempt int) time.Duration {
	return RetryBackoff[min(attempt, len(RetryBackoff))-1]
}

// FailuresBeforeExclusion is how many failed attempts at one job keep an agent away from it for good.
const FailuresBeforeExclusion = 2

// BadOutputAttempts is how many outputs may fail their checks before the file keeps its original. A second
// agent getting the same result means the file, not the first agent, is the cause.
const BadOutputAttempts = 2

// Failure reasons a job records and JobFailed carries.
const (
	ReasonLeaseExpired   = "The agent stopped reporting the job"
	ReasonInterrupted    = "The agent restarted"
	ReasonSourceGone     = "The source file is no longer in the library"
	ReasonSourceMissing  = "The source file is missing from disk"
	ReasonSourceChanged  = agentproto.ErrorSourceChanged
	ReasonUploadMissing  = "The agent reported an upload the server never completed"
	ReasonDigestMismatch = "The upload doesn't match the agent's SHA-256"
	ReasonStreamMap      = "The output's streams don't match the job"
	ReasonCopiedStreams  = "Copied audio or subtitle streams differ from the source"
	ReasonHDR10Lost      = "The output lost the HDR10 metadata"
	ReasonStricterAgent  = "The output failed the checks of an older agent"
	ReasonDecode         = "The output doesn't decode cleanly"
	ReasonCancelled      = "Cancelled by an admin"
	ReasonFileDeleted    = "The file was deleted"
	ReasonUpgraded       = "The file was replaced by an upgrade"
	ReasonTitleRemoved   = "The title was removed"
	ReasonPolicySkips    = "The transcode policy now skips the file: "
	ReasonNoAudio        = "The file has no audio for Whisper"
	ReasonBadSubtitle    = "Whisper's subtitle isn't valid SRT"
	ReasonNoCues         = "Whisper heard no speech"
)

// failure is why an attempt ended without a usable output.
type failure struct {
	reason    string
	retryable bool
	// leaseLost keeps the job away from its agent for a while instead of waiting out a backoff.
	leaseLost bool
	// interrupted queues the job again without counting the attempt.
	interrupted bool
	// crashed excludes the agent from the job at once, with no backoff.
	crashed bool
	// badOutput is an encode that ran but failed its checks. The last one keeps the original, with no error.
	badOutput bool
	outcome   string
}

func retryable(reason string) failure {
	return failure{reason: reason, retryable: true, outcome: domain.OutcomeFailed}
}

func final(reason string) failure {
	return failure{reason: reason, outcome: domain.OutcomeFailed}
}

func badOutput(reason string) failure {
	return failure{reason: reason, retryable: true, badOutput: true, outcome: domain.OutcomeFailedChecks}
}

var leaseExpired = failure{reason: ReasonLeaseExpired, retryable: true, leaseLost: true, outcome: domain.OutcomeLeaseExpired}

var interrupted = failure{reason: ReasonInterrupted, retryable: true, interrupted: true, outcome: domain.OutcomeInterrupted}

// judge checks an agent's verification report.
func judge(report agentproto.VerifyReport) (failure, bool) {
	switch {
	case !report.StreamMapOK:
		return badOutput(ReasonStreamMap), false
	case !report.CopiedStreamsOK:
		return badOutput(ReasonCopiedStreams), false
	case report.HDR10Kept != nil && !*report.HDR10Kept:
		return badOutput(ReasonHDR10Lost), false
	case !report.DecodeOK:
		return badOutput(ReasonDecode), false
	case math.Abs(report.DurationDelta) > agentproto.MaxDurationDelta:
		return badOutput(fmt.Sprintf("The output runs %.1f s off the source", report.DurationDelta)), false
	case math.Abs(report.SyncDelta) > agentproto.MaxSyncDelta:
		return badOutput(fmt.Sprintf("The output's audio is %.1f s out of sync", report.SyncDelta)), false
	case report.FrameDelta < -agentproto.MaxMissingFrames:
		return badOutput(fmt.Sprintf("The output lacks %d frames of the source", -report.FrameDelta)), false
	}
	return failure{}, true
}

// agentFailure is how a job the agent reported FAILED ends.
func agentFailure(result agentproto.JobResult) failure {
	if result.Crashed {
		return failure{reason: result.Error, retryable: true, crashed: true, outcome: domain.OutcomeFailed}
	}
	switch result.Error {
	case agentproto.ErrorSourceChanged:
		return final(ReasonSourceChanged)
	case agentproto.ErrorVerifyFailed:
		if f, ok := judge(result.Verify); !ok {
			return f
		}
		return badOutput(ReasonStricterAgent)
	}
	return retryable(result.Error)
}

// StageStates maps the stage an agent reports to the job state.
var StageStates = map[agentproto.Stage]domain.JobState{
	agentproto.StageFetching:  domain.JobStateFetching,
	agentproto.StageEncoding:  domain.JobStateEncoding,
	agentproto.StageChecking:  domain.JobStateChecking,
	agentproto.StageUploading: domain.JobStateUploading,
}
