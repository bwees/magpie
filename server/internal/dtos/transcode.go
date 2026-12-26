package dtos

import (
	"time"

	"magpie/internal/domain"
)

type AgentCapabilityResponse struct {
	Capability string    `json:"capability"` // ENC_HEVC_10 | ENC_AV1_10 | DEC_HEVC_10 | DEC_H264_8 | PIPELINE_HEVC_10 | WHISPER_VULKAN
	OK         bool      `json:"ok"`
	Error      string    `json:"error"`
	TestedAt   time.Time `json:"testedAt"`
}

type AgentDeviceResponse struct {
	ID           string                    `json:"id"`
	Vendor       string                    `json:"vendor"`
	Name         string                    `json:"name"`
	Driver       string                    `json:"driver"`
	MaxSessions  int                       `json:"maxSessions"` // 0 = unknown
	Healthy      bool                      `json:"healthy"`
	Slots        int                       `json:"slots"` // this GPU's own limit of concurrent jobs
	Capabilities []AgentCapabilityResponse `json:"capabilities"`
}

type AgentResponse struct {
	ID               string              `json:"id"`
	Hostname         string              `json:"hostname"`
	Version          string              `json:"version"`
	FFmpegVersion    string              `json:"ffmpegVersion"`
	Mode             domain.TransferMode `json:"mode"`
	SlotsOverride    *int                `json:"slotsOverride"` // null uses the default slots per GPU
	Online           bool                `json:"online"`
	Draining         bool                `json:"draining"`
	LastSeenAt       time.Time           `json:"lastSeenAt"`
	ScratchFreeBytes int64               `json:"scratchFreeBytes"`
	ThroughputBps    int64               `json:"throughputBps"` // 0 until the agent has transferred a job
	// UsableSlots is the jobs the healthy GPUs may run at once, as the scheduler counts them.
	UsableSlots int `json:"usableSlots"`
	// LifetimeSavedBytes is what the agent's swapped transcodes saved.
	LifetimeSavedBytes int64                 `json:"lifetimeSavedBytes"`
	Devices            []AgentDeviceResponse `json:"devices"`
}

type AgentByID struct {
	ID domain.AgentID `path:"id"`
}

type UpdateAgentRequest struct {
	AgentByID
	// SlotsOverride replaces the default slots per GPU. Null uses the default, and 0 drains the agent through its slots.
	SlotsOverride *int                `json:"slotsOverride" minimum:"0" maximum:"8"`
	Mode          domain.TransferMode `json:"mode"`
	Draining      bool                `json:"draining"`
}

type RetestResponse struct {
	Agent string `json:"agent"`
}

type AgentSecretResponse struct {
	Configured bool   `json:"configured"`
	Masked     string `json:"masked"`
	Secret     string `json:"secret"` // for the Copy button
}

type TranscodeSettingsResponse struct {
	Enabled           bool                           `json:"enabled"`
	TargetCodec       domain.TargetCodec             `json:"targetCodec"` // HEVC_10 | AV1_10
	Preset            domain.TranscodePreset         `json:"preset"`      // ARCHIVE | HIGH | BALANCED | SMALL
	BitrateCapsMbps   map[domain.ResolutionClass]int `json:"bitrateCapsMbps"`
	SkipAlreadyTarget bool                           `json:"skipAlreadyTarget"`
	SkipLowBitrate    bool                           `json:"skipLowBitrate"`
	LowBitratePct     int                            `json:"lowBitratePct"`
	MinSavingPct      int                            `json:"minSavingPct"`
	// EncoderOverrides replaces the calibrated quality value of an encoder.
	EncoderOverrides   map[string]int `json:"encoderOverrides"`
	TransferCap        int            `json:"transferCap"`
	DefaultSlotsPerGPU int            `json:"defaultSlotsPerGpu"`
	// Encoders is the calibration table, read-only.
	Encoders []EncoderCalibrationResponse `json:"encoders"`
}

type EncoderCalibrationResponse struct {
	Encoder    string                         `json:"encoder"`    // hevc_nvenc, av1_qsv, libx265, …
	QualityArg string                         `json:"qualityArg"` // cq | global_quality | crf
	Min        int                            `json:"min"`
	Max        int                            `json:"max"`
	Presets    map[domain.TranscodePreset]int `json:"presets"`
}

// UpdateTranscodeSettingsRequest replaces every setting; the bounds are in 12-settings. Policy.validate checks the maps.
type UpdateTranscodeSettingsRequest struct {
	Enabled            bool                           `json:"enabled"`
	TargetCodec        domain.TargetCodec             `json:"targetCodec"`
	Preset             domain.TranscodePreset         `json:"preset"`
	BitrateCapsMbps    map[domain.ResolutionClass]int `json:"bitrateCapsMbps"`
	SkipAlreadyTarget  bool                           `json:"skipAlreadyTarget"`
	SkipLowBitrate     bool                           `json:"skipLowBitrate"`
	LowBitratePct      int                            `json:"lowBitratePct" minimum:"10" maximum:"100"`
	MinSavingPct       int                            `json:"minSavingPct" minimum:"0" maximum:"90"`
	EncoderOverrides   map[string]int                 `json:"encoderOverrides"`
	TransferCap        int                            `json:"transferCap" minimum:"1" maximum:"16"`
	DefaultSlotsPerGPU int                            `json:"defaultSlotsPerGpu" minimum:"1" maximum:"4"`
}

type JobResponse struct {
	ID          string             `json:"id"`
	Kind        domain.JobKind     `json:"kind"`  // TRANSCODE | WHISPER
	State       domain.JobState    `json:"state"` // QUEUED … CANCELLED
	MediaFile   string             `json:"mediaFile"`
	Title       string             `json:"title"`
	TitleName   string             `json:"titleName"`
	Episodes    string             `json:"episodes"` // S01E02; empty for a movie
	FileName    string             `json:"fileName"`
	Origin      domain.Origin      `json:"origin"`               // DOWNLOAD | LIBRARY_SCAN | MIGRATION
	TargetCodec domain.TargetCodec `json:"targetCodec,omitzero"` // not for Whisper
	Language    domain.Language    `json:"language"`             // the subtitle Whisper writes; empty for a transcode
	Agent       *string            `json:"agent"`                // running it, or the last attempt's
	AgentName   string             `json:"agentName"`
	Attempt     int                `json:"attempt"`
	MaxAttempts int                `json:"maxAttempts"`
	Progress    float64            `json:"progress"`   // 0..1 within the current state
	Prefetched  bool               `json:"prefetched"` // fetched ahead; encodes when its slot frees
	Error       string             `json:"error"`
	QueuedAt    time.Time          `json:"queuedAt"`
	NotBefore   *time.Time         `json:"notBefore"` // a retry waits until then
	FinishedAt  *time.Time         `json:"finishedAt"`
}

type JobListResponse struct {
	Jobs []JobResponse `json:"jobs"`
	// Counts holds the jobs per state; states without jobs are absent.
	Counts map[domain.JobState]int `json:"counts"`
	// Total is the jobs the state and kind filters match, on every page.
	Total int `json:"total"`
	// Backlog is the queued jobs of files found by a library scan or a migration.
	Backlog int `json:"backlog"`
	// Skipped counts eligible files kept as they are, per reason; reasons without files are absent.
	Skipped map[domain.SkipReason]int `json:"skipped"`
}

type ListJobsRequest struct {
	States []domain.JobState `query:"state" doc:"Only jobs in these states"`
	Kind   domain.JobKind    `query:"kind" doc:"Only TRANSCODE or WHISPER jobs"`
	Limit  int               `query:"limit" default:"200" minimum:"1" doc:"At most this many jobs"`
	Offset int               `query:"offset" minimum:"0" doc:"Skip this many jobs of the order, for the next page"`
}

type JobByID struct {
	ID domain.JobID `path:"id"`
}
