package domain

// Capability is one tested device feature.
type Capability string

const (
	CapEncHEVC10      Capability = "ENC_HEVC_10"
	CapEncAV110       Capability = "ENC_AV1_10"
	CapDecHEVC10      Capability = "DEC_HEVC_10"
	CapDecH2648       Capability = "DEC_H264_8"
	CapPipelineHEVC10 Capability = "PIPELINE_HEVC_10"
	CapWhisperVulkan  Capability = "WHISPER_VULKAN"
)
