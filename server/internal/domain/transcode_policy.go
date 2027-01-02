package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/bwees/gusset/apperr"
)

// TranscodePolicy is the transcode target and the rules that pick which files are transcoded. Admins edit it
// under Settings → Transcoding.
type TranscodePolicy struct {
	Enabled     bool                    `json:"enabled"`
	TargetCodec TargetCodec             `json:"targetCodec"`
	Preset      TranscodePreset         `json:"preset"`
	CapsMbps    map[ResolutionClass]int `json:"capsMbps"`
	// SkipAlreadyTarget keeps files already in the target codec and under their cap.
	SkipAlreadyTarget bool `json:"skipAlreadyTarget"`
	// SkipLowBitrate keeps other files whose bitrate is under LowBitratePct of their cap.
	SkipLowBitrate bool `json:"skipLowBitrate"`
	LowBitratePct  int  `json:"lowBitratePct"`
	MinSavingPct   int  `json:"minSavingPct"`
	// EncoderOverrides replaces the calibrated quality value, keyed by ffmpeg encoder name.
	EncoderOverrides map[string]int `json:"encoderOverrides"`
}

const (
	DefaultCap2160Mbps   = 25
	DefaultCap1080Mbps   = 10
	DefaultCap720Mbps    = 5
	DefaultCapSDMbps     = 2
	DefaultLowBitratePct = 50
	DefaultMinSavingPct  = 15
	// VmafSamples is how many 10-second windows the agent scores with VMAF.
	VmafSamples = 6

	MinCapMbps = 1
	MaxCapMbps = 200

	KbpsPerMbps = 1000
	// The VBV buffer holds this many seconds at the maximum rate.
	BufSizeFactor = 2
)

// Validate checks the maps. The tags of UpdateTranscodeSettingsRequest check the single values.
func (p TranscodePolicy) Validate() error {
	classes := ResolutionClass("").Values()
	if len(p.CapsMbps) != len(classes) {
		return apperr.Invalid("give a bitrate cap for each of %v", classes)
	}
	for _, class := range classes {
		if limit, ok := p.CapsMbps[class]; !ok || limit < MinCapMbps || limit > MaxCapMbps {
			return apperr.Invalid("the %s cap must be %d–%d Mbps", class, MinCapMbps, MaxCapMbps)
		}
	}
	for encoder, value := range p.EncoderOverrides {
		cal, ok := Calibration.Encoders[encoder]
		if !ok {
			return apperr.Invalid("unknown encoder %q", encoder)
		}
		if !cal.Quality.Contains(value) {
			return apperr.Invalid("%s %s must be %d–%d", encoder, cal.Quality.Arg, cal.Quality.Min, cal.Quality.Max)
		}
	}
	return nil
}

const policyHashBytes = 8

// Hash changes whenever a value that decides or shapes a transcode changes, including the calibration
// table's version, so a skip recorded under an older policy is evaluated again. Turning transcoding off
// and on again keeps the hash.
func (p TranscodePolicy) Hash() string {
	hashed := struct {
		TranscodePolicy
		Enabled     bool `json:"enabled,omitempty"`
		Calibration int  `json:"calibration"`
	}{TranscodePolicy: p, Calibration: Calibration.Version}
	if len(hashed.EncoderOverrides) == 0 {
		hashed.EncoderOverrides = nil
	}
	encoded, err := json.Marshal(hashed)
	if err != nil {
		panic(err) // a struct of strings, ints and maps of them always encodes
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:policyHashBytes])
}

// The smallest frame each class holds. Width or height may reach it, so letterboxed and 4:3 sources land
// in their nominal class.
type resolutionFloor struct {
	class         ResolutionClass
	width, height int
}

var resolutionFloors = []resolutionFloor{
	{class: Resolution2160, width: 3200, height: 1800},
	{class: Resolution1080, width: 1600, height: 900},
	{class: Resolution720, width: 1100, height: 650},
}

// ResolutionClassOf groups a frame size for the bitrate caps.
func ResolutionClassOf(width, height int) ResolutionClass {
	for _, floor := range resolutionFloors {
		if width >= floor.width || height >= floor.height {
			return floor.class
		}
	}
	return ResolutionSD
}

// targetVideo is the ffmpeg codec name, bit depth, label and the capability an agent needs for a target.
type targetVideo struct {
	Codec    string
	BitDepth int
	label    string
	Needs    Capability
}

const TenBit = 10

var TargetVideos = map[TargetCodec]targetVideo{
	TargetHEVC10: {Codec: VideoCodecHEVC, BitDepth: TenBit, label: "HEVC 10-bit", Needs: CapEncHEVC10},
	TargetAV110:  {Codec: VideoCodecAV1, BitDepth: TenBit, label: "AV1 10-bit", Needs: CapEncAV110},
}

// SpokenAudio is the track to listen to for a subtitle: the first one in its language, else the default
// one, else the first one. ok is false for a file without audio.
func SpokenAudio(info MediaInfo, language Language) (audio Stream, ok bool) {
	preferences := []func(Stream) bool{
		func(s Stream) bool { return s.Language == language },
		func(s Stream) bool { return s.Default },
		func(Stream) bool { return true },
	}
	for _, prefer := range preferences {
		i := slices.IndexFunc(info.Streams, func(s Stream) bool { return s.Kind == StreamAudio && prefer(s) })
		if i >= 0 {
			return info.Streams[i], true
		}
	}
	return Stream{}, false
}

func FirstVideo(info MediaInfo) (Stream, bool) {
	i := slices.IndexFunc(info.Streams, func(s Stream) bool { return s.Kind == StreamVideo })
	if i < 0 {
		return Stream{}, false
	}
	return info.Streams[i], true
}

// videoBitrateKbps is the video stream's own bitrate when the file tags it, else the whole file's.
func videoBitrateKbps(info MediaInfo) int {
	if video, ok := FirstVideo(info); ok && video.BitrateKbps > 0 {
		return video.BitrateKbps
	}
	return info.BitrateKbps
}

// FileFacts is what the policy needs to know about one eligible file.
type FileFacts struct {
	Info     MediaInfo
	Excluded bool
	// DoneUnderPolicy: Magpie already transcoded the file, or found it not worth it, under this policy.
	DoneUnderPolicy bool
	// CapableAgentSeen: some agent, online or not, once passed the target's test encode.
	CapableAgentSeen bool
}

// PolicyResult is what evaluating a file decides.
type PolicyResult string

const (
	ResultQueue PolicyResult = "QUEUE"
	ResultSkip  PolicyResult = "SKIP"
	ResultDone  PolicyResult = "DONE"
)

type TranscodeDecision struct {
	Result PolicyResult
	Skip   SkipReason
	Detail string
	Plan   JobPlan
}

func skipped(reason SkipReason, detail string) TranscodeDecision {
	return TranscodeDecision{Result: ResultSkip, Skip: reason, Detail: detail}
}

// Decide applies the policy's rules to one file; the first that matches wins.
func (p TranscodePolicy) Decide(facts FileFacts) TranscodeDecision {
	target := TargetVideos[p.TargetCodec]
	video, _ := FirstVideo(facts.Info)
	class := ResolutionClassOf(facts.Info.Width, facts.Info.Height)
	capKbps := p.CapsMbps[class] * KbpsPerMbps
	bitrate := videoBitrateKbps(facts.Info)
	isTarget := strings.EqualFold(video.Codec, target.Codec)

	switch {
	case facts.Excluded:
		return skipped(SkipExcluded, "Excluded from transcoding")
	case facts.Info.HDR == HDRDolbyVision || facts.Info.HDR == HDR10Plus:
		return skipped(SkipHDRDynamic, fmt.Sprintf("%s keeps its original encode", hdrLabels[facts.Info.HDR]))
	case facts.DoneUnderPolicy:
		return TranscodeDecision{Result: ResultDone}
	case p.SkipAlreadyTarget && isTarget && bitrate <= capKbps:
		return skipped(SkipAlreadyTarget, fmt.Sprintf("Already %s at %s, within the %s cap of %d Mbps",
			strings.ToUpper(target.Codec), mbps(bitrate), class, p.CapsMbps[class]))
	case p.SkipLowBitrate && !isTarget && bitrate > 0 && bitrate*TranscodePercent < p.LowBitratePct*capKbps:
		return skipped(SkipLowBitrate, fmt.Sprintf("%s is under %d%% of the %s cap of %d Mbps",
			mbps(bitrate), p.LowBitratePct, class, p.CapsMbps[class]))
	case !facts.CapableAgentSeen:
		return skipped(SkipNoCapableAgent, "No agent has passed the "+target.label+" test encode")
	}
	return TranscodeDecision{Result: ResultQueue, Plan: JobPlan{
		TargetCodec: p.TargetCodec,
		MaxRateKbps: capKbps,
		HDR10:       facts.Info.HDR == HDR10,
		PolicyHash:  p.Hash(),
	}}
}

var hdrLabels = map[HDRFormat]string{
	HDRDolbyVision: "Dolby Vision",
	HDR10Plus:      "HDR10+",
}

func mbps(kbps int) string {
	return fmt.Sprintf("%.1f Mbps", float64(kbps)/KbpsPerMbps)
}

// JobPlan is what a queued transcode job keeps until it is offered.
type JobPlan struct {
	TargetCodec TargetCodec
	MaxRateKbps int
	HDR10       bool
	PolicyHash  string
}
