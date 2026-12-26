package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	jobsTable               = "transcode_jobs"
	attemptsTable           = "transcode_job_attempts"
	eligibleFilesTable      = "transcode_eligible_files"
	exclusionsTable         = "transcode_exclusions"
	skipsTable              = "transcode_skips"
	passedCapabilitiesTable = "transcode_passed_capabilities"

	NewestJobsFirst = "queued_at DESC, id DESC"
	OfferOrder      = "priority DESC, queued_at, id"
)

type JobRow struct {
	ID             domain.JobID `gorm:"primaryKey"`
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
	HDR10          bool            `gorm:"column:hdr10"`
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
	SourceETag     string `gorm:"column:source_etag"`
	TransferETag   string `gorm:"column:transfer_etag"`
	SourceSize     int64
	StagingPath    string
	Spec           *string
	Result         *string
	OutputSHA256   string `gorm:"column:output_sha256"`
	OutputSize     int64
	Progress       float64
	Error          string
	QueuedAt       time.Time
	UpdatedAt      time.Time `gorm:"autoUpdateTime:false"`
	FinishedAt     *time.Time
}

func (JobRow) TableName() string { return jobsTable }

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
	JobID     domain.JobID `gorm:"primaryKey"`
	Attempt   int          `gorm:"primaryKey"`
	AgentID   domain.AgentID
	Outcome   string
	Error     string
	StartedAt time.Time
	EndedAt   *time.Time
}

func (AttemptRow) TableName() string { return attemptsTable }

type EligibleFileRow struct {
	MediaFileID domain.MediaFileID `gorm:"primaryKey"`
	TitleID     domain.TitleID
	Origin      domain.Origin
	CutoffMetAt time.Time
}

func (EligibleFileRow) TableName() string { return eligibleFilesTable }

type ExclusionRow struct {
	Scope domain.ExclusionScope `gorm:"primaryKey"`
	Ref   string                `gorm:"primaryKey"`
}

func (ExclusionRow) TableName() string { return exclusionsTable }

type SkipRow struct {
	MediaFileID domain.MediaFileID `gorm:"primaryKey"`
	Reason      domain.SkipReason
	Detail      string
	PolicyHash  string
	SkippedAt   time.Time
}

func (SkipRow) TableName() string { return skipsTable }

type PassedCapabilityRow struct {
	Capability domain.Capability `gorm:"primaryKey"`
	AgentID    domain.AgentID
	PassedAt   time.Time
}

func (PassedCapabilityRow) TableName() string { return passedCapabilitiesTable }

const (
	AgentsTable       = "transcode_agents"
	DevicesTable      = "transcode_agent_devices"
	capabilitiesTable = "transcode_device_capabilities"
)

type AgentRow struct {
	ID               string `gorm:"primaryKey"`
	Hostname         string
	Version          string
	FFmpegVersion    string `gorm:"column:ffmpeg_version"`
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

func (AgentRow) TableName() string { return AgentsTable }

type DeviceRow struct {
	AgentID     string `gorm:"primaryKey"`
	DeviceID    string `gorm:"primaryKey"`
	Vendor      string
	Name        string
	Driver      string
	MaxSessions int
	Healthy     bool
	RetestAt    *time.Time
	TestedAt    time.Time
}

func (DeviceRow) TableName() string { return DevicesTable }

type CapabilityRow struct {
	AgentID    string `gorm:"primaryKey"`
	DeviceID   string `gorm:"primaryKey"`
	Capability string `gorm:"primaryKey"`
	OK         bool   `gorm:"column:ok"`
	Error      string
	TestedAt   time.Time
}

func (CapabilityRow) TableName() string { return capabilitiesTable }

// Needs is the capability a device must have passed to run the job.
func (r JobRow) Needs() domain.Capability {
	if r.Kind == domain.JobKindWhisper {
		return domain.CapWhisperVulkan
	}
	return domain.TargetVideos[r.TargetCodec].Needs
}
