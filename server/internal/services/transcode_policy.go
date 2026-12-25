package services

import (
	"fmt"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

// ffmpeg encoder names.
const (
	EncoderHEVCNVENC = "hevc_nvenc"
	EncoderAV1NVENC  = "av1_nvenc"
	EncoderHEVCQSV   = "hevc_qsv"
	EncoderAV1QSV    = "av1_qsv"
	EncoderHEVCVAAPI = "hevc_vaapi"
	EncoderAV1VAAPI  = "av1_vaapi"
	EncoderLibx265   = "libx265"
	EncoderSVTAV1    = "libsvtav1"
)

var encoders = map[agentproto.Vendor]map[domain.TargetCodec]string{
	agentproto.VendorNVIDIA: {domain.TargetHEVC10: EncoderHEVCNVENC, domain.TargetAV110: EncoderAV1NVENC},
	agentproto.VendorIntel:  {domain.TargetHEVC10: EncoderHEVCQSV, domain.TargetAV110: EncoderAV1QSV},
	agentproto.VendorAMD:    {domain.TargetHEVC10: EncoderHEVCVAAPI, domain.TargetAV110: EncoderAV1VAAPI},
	agentproto.VendorCPU:    {domain.TargetHEVC10: EncoderLibx265, domain.TargetAV110: EncoderSVTAV1},
}

// streamsOf lists the source indexes of one kind of stream, in source order.
func streamsOf(info domain.MediaInfo, kind domain.StreamKind) []int {
	indexes := []int{}
	for _, s := range info.Streams {
		if s.Kind == kind {
			indexes = append(indexes, s.Index)
		}
	}
	return indexes
}

// transcodeParams builds the encode for one device, keeping the audio and subtitle streams in keep.
func transcodeParams(policy domain.TranscodePolicy, plan domain.JobPlan, vendor agentproto.Vendor, source domain.MediaInfo, keep keptLanguages) (agentproto.TranscodeParams, error) {
	video, ok := domain.TargetVideos[plan.TargetCodec]
	if !ok {
		return agentproto.TranscodeParams{}, fmt.Errorf("transcode: unknown target %q", plan.TargetCodec)
	}
	encoder, ok := encoders[vendor][plan.TargetCodec]
	if !ok {
		return agentproto.TranscodeParams{}, fmt.Errorf("transcode: no %s encoder for %s devices", plan.TargetCodec, vendor)
	}
	args, err := encoderArgs(encoder, policy.Preset, policy.EncoderOverrides, plan.MaxRateKbps)
	if err != nil {
		return agentproto.TranscodeParams{}, err
	}
	audio, subs := keptTracks(source, keep)
	return agentproto.TranscodeParams{
		Codec:        video.Codec,
		BitDepth:     video.BitDepth,
		Encoder:      encoder,
		EncoderArgs:  args,
		MaxRateKbps:  plan.MaxRateKbps,
		BufSizeKbps:  plan.MaxRateKbps * domain.BufSizeFactor,
		KeepAudio:    audio,
		KeepSubs:     subs,
		HDR10:        plan.HDR10,
		VMAFSamples:  domain.VmafSamples,
		MinSavingPct: policy.MinSavingPct,
	}, nil
}

// Job priorities: higher is offered first.
const (
	PriorityBacklog  = 0
	priorityDownload = 1
	PriorityWhisper  = 2
)

// transcodePriority runs downloads ahead of files found by a library scan or a migration.
func transcodePriority(origin domain.Origin) int {
	if origin == domain.OriginDownload {
		return priorityDownload
	}
	return PriorityBacklog
}
