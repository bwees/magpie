package domain

// Attempt outcomes recorded in transcode_job_attempts.
const (
	OutcomeUploaded     = "UPLOADED"
	OutcomeNotWorthIt   = "NOT_WORTH_IT"
	OutcomeFailed       = "FAILED"
	OutcomeLeaseExpired = "LEASE_EXPIRED"
	OutcomeFailedChecks = "FAILED_CHECKS"
	OutcomeInterrupted  = "INTERRUPTED"
	OutcomeCancelled    = "CANCELLED"
	OutcomeSwapped      = "SWAPPED"
)

// FailedOutcomes count towards excluding an agent from a job. A lost lease doesn't: it is usually a
// restart, and the agent may come back to resume.
var FailedOutcomes = []string{OutcomeFailed, OutcomeFailedChecks}
