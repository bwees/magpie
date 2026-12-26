package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

type JobRow struct {
	ID             domain.JobID
	Kind           domain.JobKind
	MediaFileID    domain.MediaFileID
	TitleID        domain.TitleID
	Origin         domain.Origin
	State          domain.JobState
	Priority       int
	Attempt        int
	NotBefore      *time.Time
	TargetCodec    domain.TargetCodec
	MaxRateKbps    int
	HDR10          bool
	PolicyHash     string          // TRANSCODE jobs: the policy they were queued under
	Language       domain.Language // WHISPER jobs only, like WhisperModel
	WhisperModel   string
	AgentID        *domain.AgentID
	DeviceID       *string
	OfferedAt      *time.Time
	LeaseExpiresAt *time.Time
	Prefetch       bool
	LastAgentID    *domain.AgentID
	AvoidAgentID   *domain.AgentID
	AvoidUntil     *time.Time
	ExcludedAgents string
	SourceETag     string `ant:"column=source_etag"`
	TransferETag   string `ant:"column=transfer_etag"`
	SourceSize     int64
	StagingPath    string
	Spec           *string
	Result         *string
	OutputSHA256   string
	OutputSize     int64
	Progress       float64
	Error          string
	QueuedAt       time.Time
	UpdatedAt      time.Time
	FinishedAt     *time.Time
}

func (JobRow) Configure(b *ant.ModelBuilder[JobRow]) {
	b.Table("transcode_jobs")
	b.NoTimestamps()
	b.Index(&Jobs.AgentID).Name("transcode_jobs_agent")
	b.Index(&Jobs.MediaFileID).And(&Jobs.QueuedAt).Name("transcode_jobs_media_file")
	b.Index(&Jobs.State).And(&Jobs.Priority).And(&Jobs.QueuedAt).Name("transcode_jobs_state")
	b.Index(&Jobs.TitleID).Name("transcode_jobs_title")
	b.Index(&Jobs.MediaFileID).And(&Jobs.Kind).And(&Jobs.Language).And(&Jobs.State).Name("transcode_jobs_whisper")
	b.Check("transcode_jobs_excluded_agents_check", "json_valid(excluded_agents)")
	b.Check("transcode_jobs_spec_check", "spec IS NULL OR json_valid(spec)")
	b.Check("transcode_jobs_result_check", "result IS NULL OR json_valid(result)")
}

func (r JobRow) Job() domain.Job {
	return domain.Job{
		ID:         r.ID,
		Kind:       r.Kind,
		MediaFile:  r.MediaFileID,
		State:      r.State,
		Priority:   r.Priority,
		Agent:      r.AgentID,
		Attempt:    r.Attempt,
		Progress:   r.Progress,
		Error:      r.Error,
		QueuedAt:   r.QueuedAt,
		FinishedAt: r.FinishedAt,
	}
}

func (r JobRow) Excluded() ([]domain.AgentID, error) {
	var agents []domain.AgentID
	if err := json.Unmarshal([]byte(r.ExcludedAgents), &agents); err != nil {
		return nil, fmt.Errorf("decoding excluded agents of job %s: %w", r.ID, err)
	}
	return agents, nil
}

func (r JobRow) JobSpec() (agentproto.JobSpec, error) {
	var spec agentproto.JobSpec
	if r.Spec == nil {
		return spec, fmt.Errorf("job %s has no spec", r.ID)
	}
	return spec, json.Unmarshal([]byte(*r.Spec), &spec)
}

func (r JobRow) JobResult() (agentproto.JobResult, error) {
	var result agentproto.JobResult
	if r.Result == nil {
		return result, fmt.Errorf("job %s has no result", r.ID)
	}
	return result, json.Unmarshal([]byte(*r.Result), &result)
}

func (r JobRow) Plan() domain.JobPlan {
	return domain.JobPlan{TargetCodec: r.TargetCodec, MaxRateKbps: r.MaxRateKbps, HDR10: r.HDR10, PolicyHash: r.PolicyHash}
}

// Backlog is a transcode of a file a library scan or a migration found; it runs on spare slots only.
func (r JobRow) Backlog() bool {
	return r.Kind == domain.JobKindTranscode && r.Origin != domain.OriginDownload
}

type AttemptRow struct {
	JobID     domain.JobID
	Attempt   int
	AgentID   domain.AgentID
	Outcome   string
	Error     string
	StartedAt time.Time
	EndedAt   *time.Time
}

func (AttemptRow) Configure(b *ant.ModelBuilder[AttemptRow]) {
	b.Table("transcode_job_attempts")
	b.CompositeKey(ant.F(&JobAttempts.JobID), ant.F(&JobAttempts.Attempt))
	b.ForeignKey(ant.F(&JobAttempts.JobID)).References(ant.F(&Jobs.ID)).OnDelete(ant.Cascade).NoIndex()
}

type EligibleFileRow struct {
	MediaFileID domain.MediaFileID
	TitleID     domain.TitleID
	Origin      domain.Origin
	CutoffMetAt time.Time
}

func (EligibleFileRow) Configure(b *ant.ModelBuilder[EligibleFileRow]) {
	b.Table("transcode_eligible_files")
	b.Key(&EligibleFiles.MediaFileID)
	b.Index(&EligibleFiles.TitleID).Name("transcode_eligible_files_title")
}

type ExclusionRow struct {
	Scope domain.ExclusionScope
	Ref   string
}

func (ExclusionRow) Configure(b *ant.ModelBuilder[ExclusionRow]) {
	b.Table("transcode_exclusions")
	b.CompositeKey(ant.F(&TranscodeExclusions.Scope), ant.F(&TranscodeExclusions.Ref))
}

type SkipRow struct {
	MediaFileID domain.MediaFileID
	Reason      domain.SkipReason
	Detail      string
	PolicyHash  string
	SkippedAt   time.Time
}

func (SkipRow) Configure(b *ant.ModelBuilder[SkipRow]) {
	b.Table("transcode_skips")
	b.Key(&TranscodeSkips.MediaFileID)
	b.Index(&TranscodeSkips.Reason).Name("transcode_skips_reason")
}

type PassedCapabilityRow struct {
	Capability domain.Capability
	AgentID    domain.AgentID
	PassedAt   time.Time
}

func (PassedCapabilityRow) Configure(b *ant.ModelBuilder[PassedCapabilityRow]) {
	b.Table("transcode_passed_capabilities")
	b.Key(&PassedCapabilities.Capability)
}

type AgentRow struct {
	ID               string
	Hostname         string
	Version          string
	FFmpegVersion    string `ant:"column=ffmpeg_version"`
	ReportedMode     string
	ModeOverride     *string
	SlotsOverride    *int
	Online           bool
	Draining         bool
	LastSeenAt       time.Time
	ScratchFreeBytes int64
	ThroughputBps    int64
	CreatedAt        time.Time
}

func (AgentRow) Configure(b *ant.ModelBuilder[AgentRow]) {
	b.Table("transcode_agents")
	b.NoTimestamps()
	b.Index(&Agents.Online).And(&Agents.LastSeenAt).Name("transcode_agents_online_last_seen")
}

type DeviceRow struct {
	AgentID     string
	DeviceID    string
	Vendor      string
	Name        string
	Driver      string
	MaxSessions int
	Healthy     bool
	RetestAt    *time.Time
	TestedAt    time.Time
}

func (DeviceRow) Configure(b *ant.ModelBuilder[DeviceRow]) {
	b.Table("transcode_agent_devices")
	b.CompositeKey(ant.F(&AgentDevices.AgentID), ant.F(&AgentDevices.DeviceID))
	b.ForeignKey(ant.F(&AgentDevices.AgentID)).References(ant.F(&Agents.ID)).OnDelete(ant.Cascade).NoIndex()
}

type CapabilityRow struct {
	AgentID    string
	DeviceID   string
	Capability string
	OK         bool
	Error      string
	TestedAt   time.Time
}

func (CapabilityRow) Configure(b *ant.ModelBuilder[CapabilityRow]) {
	b.Table("transcode_device_capabilities")
	b.CompositeKey(ant.F(&DeviceCapabilities.AgentID), ant.F(&DeviceCapabilities.DeviceID), ant.F(&DeviceCapabilities.Capability))
	b.ForeignKey(ant.F(&DeviceCapabilities.AgentID), ant.F(&DeviceCapabilities.DeviceID)).References(ant.F(&AgentDevices.AgentID), ant.F(&AgentDevices.DeviceID)).OnDelete(ant.Cascade).NoIndex()
}

// Needs is the capability a device must have passed to run the job.
func (r JobRow) Needs() domain.Capability {
	if r.Kind == domain.JobKindWhisper {
		return domain.CapWhisperVulkan
	}
	return domain.TargetVideos[r.TargetCodec].Needs
}
