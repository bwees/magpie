package domain

import (
	"slices"
	"time"
)

// Whisper model names, as whisper.cpp spells them.
const (
	WhisperModelLargeV3Turbo = "large-v3-turbo"
	WhisperModelLargeV3      = "large-v3"
	WhisperModelMedium       = "medium"
	WhisperModelSmall        = "small"
)

// SkipReason says why a file keeps its original encode.
type SkipReason string

const (
	SkipExcluded       SkipReason = "EXCLUDED"
	SkipHDRDynamic     SkipReason = "HDR_DYNAMIC"
	SkipAlreadyTarget  SkipReason = "ALREADY_TARGET"
	SkipLowBitrate     SkipReason = "LOW_BITRATE"
	SkipNotWorthIt     SkipReason = "NOT_WORTH_IT"
	SkipNoCapableAgent SkipReason = "NO_CAPABLE_AGENT"
)

func (SkipReason) Values() []SkipReason {
	return []SkipReason{SkipExcluded, SkipHDRDynamic, SkipAlreadyTarget, SkipLowBitrate, SkipNotWorthIt, SkipNoCapableAgent}
}

// TranscodeStats.VideoCodec values are ffmpeg codec names.
const (
	VideoCodecHEVC = "hevc"
	VideoCodecAV1  = "av1"
)

type JobKind string

const (
	JobKindTranscode JobKind = "TRANSCODE"
	JobKindWhisper   JobKind = "WHISPER"
)

func (JobKind) Values() []JobKind { return []JobKind{JobKindTranscode, JobKindWhisper} }

type JobState string

const (
	JobStateQueued     JobState = "QUEUED"
	JobStateOffered    JobState = "OFFERED"
	JobStateLeased     JobState = "LEASED"
	JobStateFetching   JobState = "FETCHING"
	JobStateEncoding   JobState = "ENCODING"
	JobStateChecking   JobState = "CHECKING" // the agent checks its output before the upload; VERIFYING is the server's check
	JobStateUploading  JobState = "UPLOADING"
	JobStateVerifying  JobState = "VERIFYING"
	JobStateVerified   JobState = "VERIFIED"
	JobStateSwapped    JobState = "SWAPPED"
	JobStateCompleted  JobState = "COMPLETED"
	JobStateFailed     JobState = "FAILED"
	JobStateNotWorthIt JobState = "NOT_WORTH_IT"
	JobStateCancelled  JobState = "CANCELLED"
)

func (JobState) Values() []JobState {
	return []JobState{
		JobStateQueued, JobStateOffered, JobStateLeased, JobStateFetching, JobStateEncoding, JobStateChecking, JobStateUploading,
		JobStateVerifying, JobStateVerified, JobStateSwapped, JobStateCompleted, JobStateFailed, JobStateNotWorthIt, JobStateCancelled,
	}
}

var activeStates = []JobState{JobStateOffered, JobStateLeased, JobStateFetching, JobStateEncoding, JobStateChecking, JobStateUploading, JobStateVerifying}

// Active reports whether s is one of OFFERED through VERIFYING, the states ActiveJobs returns.
func (s JobState) Active() bool { return slices.Contains(activeStates, s) }

type Job struct {
	ID         JobID
	Kind       JobKind
	MediaFile  MediaFileID
	State      JobState
	Priority   int // higher is offered first
	Agent      *AgentID
	Attempt    int
	Progress   float64 // 0..1, last durable value
	Error      string
	QueuedAt   time.Time
	FinishedAt *time.Time
}

type QueueSummary struct {
	Counts map[JobState]int // states with no jobs are absent
	// EstimatedSavedBytes is the expected size reduction of every QUEUED transcode job.
	EstimatedSavedBytes int64
}

// TransferMode is how an agent reads the source.
type TransferMode string

const (
	TransferDownloadFirst TransferMode = "DOWNLOAD_FIRST"
	TransferDirectRead    TransferMode = "DIRECT_READ"
)

func (TransferMode) Values() []TransferMode {
	return []TransferMode{TransferDownloadFirst, TransferDirectRead}
}

type Agent struct {
	ID               AgentID
	Hostname         string
	Version          string
	FFmpegVersion    string
	Mode             TransferMode
	SlotsOverride    *int
	Online           bool
	Draining         bool
	LastSeenAt       time.Time
	ScratchFreeBytes int64
	ThroughputBps    int64 // EWMA
	Devices          []AgentDevice
	Jobs             []JobID // jobs the agent currently holds
}

type AgentDevice struct {
	ID           string // cuda:0, /dev/dri/renderD128
	Vendor       string // NVIDIA | INTEL | AMD
	Name         string
	Driver       string
	MaxSessions  int // 0 = unknown
	Healthy      bool
	Capabilities []CapabilityTest
}

type CapabilityTest struct {
	Name     string // ENC_HEVC_10 | ENC_AV1_10 | DEC_H264_8 | … | WHISPER_VULKAN
	OK       bool
	Error    string
	TestedAt time.Time
}

type TargetCodec string

const (
	TargetHEVC10 TargetCodec = "HEVC_10"
	TargetAV110  TargetCodec = "AV1_10"
)

func (TargetCodec) Values() []TargetCodec { return []TargetCodec{TargetHEVC10, TargetAV110} }

type TranscodePreset string

const (
	PresetArchive  TranscodePreset = "ARCHIVE"
	PresetHigh     TranscodePreset = "HIGH"
	PresetBalanced TranscodePreset = "BALANCED"
	PresetSmall    TranscodePreset = "SMALL"
)

// Values are from the highest quality to the smallest files.
func (TranscodePreset) Values() []TranscodePreset {
	return []TranscodePreset{PresetArchive, PresetHigh, PresetBalanced, PresetSmall}
}

// ResolutionClass groups sources for bitrate caps.
type ResolutionClass string

const (
	Resolution2160 ResolutionClass = "2160P"
	Resolution1080 ResolutionClass = "1080P"
	Resolution720  ResolutionClass = "720P"
	ResolutionSD   ResolutionClass = "SD"
)

// Values are from the largest frame down.
func (ResolutionClass) Values() []ResolutionClass {
	return []ResolutionClass{Resolution2160, Resolution1080, Resolution720, ResolutionSD}
}

type TranscodeTarget struct {
	Codec    TargetCodec
	Preset   TranscodePreset
	CapsMbps map[ResolutionClass]int
}

type calibrationTable struct {
	Version  int                           `json:"version"`
	Encoders map[string]EncoderCalibration `json:"encoders"`
}

// AgentOverrides are the per-agent settings an admin edits on Activity → Agents.
type AgentOverrides struct {
	// SlotsOverride replaces the default slots per GPU; nil uses the default.
	SlotsOverride *int
	Mode          TransferMode
	Draining      bool
}
