// Package encode runs a transcode job's ffmpeg work on the agent: the encode on the device's hardware
// pipeline, with a CPU-decode fallback, and the checks of the output before it is uploaded.
// Spec: docs/spec/contexts/transcode.md#agent-side-job-run.
package encode

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	DefaultFFmpeg  = "ffmpeg"
	DefaultFFprobe = "ffprobe"

	cudaPrefix = "cuda:"
	// qsvUploadFrames is the surface pool QSV encoders need from hwupload.
	qsvUploadFrames = "64"
	// subtitlesForMatroska is what mp4 text subtitles become, since Matroska can't hold mov_text.
	subtitlesForMatroska = "srt"
	movText              = "mov_text"
	hevcPrefix           = "hevc_"
	hevcMain10           = "main10"
	matroska             = "matroska"
	softwareTenBit       = "yuv420p10le"
	x265Quiet            = "log-level=error"
	kbps                 = "k"
)

// Encoder builds and runs ffmpeg commands.
type Encoder struct {
	Runner  Runner
	FFmpeg  string
	FFprobe string
}

func New() *Encoder {
	return &Encoder{Runner: ExecRunner{}, FFmpeg: DefaultFFmpeg, FFprobe: DefaultFFprobe}
}

// Job is one encode: the server's spec, the device it runs on, and the probed source.
type Job struct {
	Spec   agentproto.JobSpec
	Device agentproto.DeviceReport
	Input  Input
	Source Media
	Output string
	// Progress receives the share of the source the encode, then the decode check, has done and its
	// speed as a multiple of realtime.
	Progress func(fraction, speed float64)
}

func (j Job) params() agentproto.TranscodeParams {
	if j.Spec.Transcode == nil {
		return agentproto.TranscodeParams{}
	}
	return *j.Spec.Transcode
}

// pipeline is how one vendor's devices decode, convert to 10-bit and encode.
type pipeline struct {
	// device opens the device for hardware decode and filters.
	device func(id string) []string
	// decode keeps decoded frames on the device.
	decode []string
	// gpuFilter converts frames already on the device; cpuFilter uploads frames the CPU decoded.
	gpuFilter, cpuFilter string
	// encoder adds the options that pick the device for the encoder.
	encoder func(id string) []string
}

var pipelines = map[agentproto.Vendor]pipeline{
	agentproto.VendorNVIDIA: {
		device: func(id string) []string {
			return []string{"-init_hw_device", "cuda=gpu:" + strings.TrimPrefix(id, cudaPrefix), "-filter_hw_device", "gpu"}
		},
		decode:    []string{"-hwaccel", "cuda", "-hwaccel_output_format", "cuda"},
		gpuFilter: "scale_cuda=format=p010le",
		cpuFilter: "format=p010le",
		encoder:   func(id string) []string { return []string{"-gpu", strings.TrimPrefix(id, cudaPrefix)} },
	},
	agentproto.VendorIntel: {
		device: func(id string) []string {
			return []string{"-init_hw_device", "vaapi=va:" + id, "-init_hw_device", "qsv=qs@va", "-filter_hw_device", "qs"}
		},
		decode:    []string{"-hwaccel", "qsv", "-hwaccel_output_format", "qsv"},
		gpuFilter: "vpp_qsv=format=p010",
		cpuFilter: "format=p010le,hwupload=extra_hw_frames=" + qsvUploadFrames,
		encoder:   func(string) []string { return nil },
	},
	agentproto.VendorAMD: {
		device: func(id string) []string {
			return []string{"-init_hw_device", "vaapi=va:" + id, "-filter_hw_device", "va"}
		},
		decode:    []string{"-hwaccel", "vaapi", "-hwaccel_output_format", "vaapi"},
		gpuFilter: "scale_vaapi=format=p010",
		cpuFilter: "format=p010le,hwupload",
		encoder:   func(string) []string { return nil },
	},
}

// decodeCapability is the capability a device must have passed to decode a video itself.
func decodeCapability(codec string, depth int) (domain.Capability, bool) {
	switch {
	case codec == "h264" && depth == eightBit:
		return domain.CapDecH2648, true
	case codec == "hevc" && depth <= tenBit:
		return domain.CapDecHEVC10, true
	}
	return "", false
}

func passed(device agentproto.DeviceReport, c domain.Capability) bool {
	return slices.ContainsFunc(device.Capabilities, func(r agentproto.CapabilityResult) bool { return r.Capability == c && r.OK })
}

// HardwareDecode reports whether the job can run without leaving the GPU: the device decodes the source
// and passed the full pipeline test. H.264 10-bit, for one, never can.
func HardwareDecode(job Job) bool {
	if _, ok := pipelines[job.Device.Vendor]; !ok {
		return false
	}
	video, ok := job.Source.Video()
	if !ok {
		return false
	}
	needs, ok := decodeCapability(video.Codec, video.BitDepth())
	return ok && passed(job.Device, needs) && passed(job.Device, domain.CapPipelineHEVC10)
}

// Args builds the ffmpeg command line of the encode. hardwareDecode keeps frames on the GPU; otherwise
// the CPU decodes and the frames are uploaded to the encoder.
func Args(job Job, hardwareDecode bool) []string {
	params := job.params()
	args := []string{"-hide_banner", "-nostdin", "-y", "-v", "error", "-progress", "pipe:1", "-nostats"}
	line, hardware := pipelines[job.Device.Vendor]
	if hardware {
		args = append(args, line.device(job.Device.DeviceID)...)
		if hardwareDecode {
			args = append(args, line.decode...)
		}
	}
	args = append(args, job.Input.args()...)

	video, _ := job.Source.Video()
	args = append(args, "-map", "0:"+strconv.Itoa(video.Index))
	for _, index := range slices.Concat(params.KeepAudio, params.KeepSubs) {
		args = append(args, "-map", "0:"+strconv.Itoa(index))
	}
	args = append(args, "-map", "0:t?", "-map_metadata", "0", "-map_chapters", "0", "-c", "copy")
	for i, index := range params.KeepSubs {
		if s, ok := job.Source.Stream(index); ok && s.Codec == movText {
			args = append(args, "-c:s:"+strconv.Itoa(i), subtitlesForMatroska)
		}
	}

	args = append(args, "-c:v:0", params.Encoder)
	switch {
	case hardware && hardwareDecode:
		args = append(args, "-vf", line.gpuFilter)
	case hardware:
		args = append(args, "-vf", line.cpuFilter)
	default:
		args = append(args, "-pix_fmt", softwareTenBit)
	}
	if hardware {
		args = append(args, line.encoder(job.Device.DeviceID)...)
		if strings.HasPrefix(params.Encoder, hevcPrefix) {
			args = append(args, "-profile:v", hevcMain10)
		}
	}
	if params.Encoder == "libx265" {
		args = append(args, "-x265-params", x265Quiet)
	}
	for _, key := range slices.Sorted(maps.Keys(params.EncoderArgs)) {
		args = append(args, "-"+key, params.EncoderArgs[key])
	}
	if params.MaxRateKbps > 0 {
		args = append(args, "-maxrate", strconv.Itoa(params.MaxRateKbps)+kbps, "-bufsize", strconv.Itoa(params.BufSizeKbps)+kbps)
	}
	return append(args, "-f", matroska, job.Output)
}

// Transcode encodes the job.
func (e *Encoder) Transcode(ctx context.Context, job Job, hardwareDecode bool) error {
	progress := newProgressParser(job)
	stderr, err := e.watch(ctx, Args(job, hardwareDecode), &progress)
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, lastLines(stderr))
	}
	return nil
}

// stallTimeout is how long ffmpeg may go without a new frame. A hung GPU driver never returns an error.
const stallTimeout = 10 * time.Minute

var errStalled = fmt.Errorf("no new frame for %s", stallTimeout)

// watch runs ffmpeg and stops it when it stalls, which counts as a crash.
func (e *Encoder) watch(ctx context.Context, args []string, progress *progressParser) (stderr string, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stalled := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer stalled.Stop()
	progress.advanced = func() { stalled.Reset(stallTimeout) }
	_, stderr, err = e.Runner.Run(ctx, Command{Name: e.FFmpeg, Args: args, OnLine: progress.line})
	if err != nil && errors.Is(context.Cause(ctx), errStalled) {
		err = fmt.Errorf("%w: %w", ErrCrashed, errStalled)
	}
	return stderr, err
}

// errorLines is how many of ffmpeg's last stderr lines an encode error keeps. ffmpeg ends with its own
// error, after any warnings the GPU driver wrote first.
const (
	errorLines         = 3
	errorLineSeparator = " | "
)

func lastLines(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	return strings.Join(lines[max(0, len(lines)-errorLines):], errorLineSeparator)
}

// progressParser reads ffmpeg's -progress key=value lines.
type progressParser struct {
	duration float64
	fps      float64
	speed    float64
	// frames is how many video frames ffmpeg has written so far.
	frames   int
	report   func(fraction, speed float64)
	advanced func()
}

const (
	progressFrame   = "frame"
	progressOutTime = "out_time_us"
	progressSpeed   = "speed"
	speedSuffix     = "x"
	microsPerSecond = 1e6
)

func (p *progressParser) line(line string) {
	key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return
	}
	switch key {
	case progressFrame:
		if frames, err := strconv.Atoi(value); err == nil && frames > p.frames {
			p.frames = frames
			p.advanced()
		}
	case progressSpeed:
		if speed, err := strconv.ParseFloat(strings.TrimSuffix(value, speedSuffix), 64); err == nil {
			p.speed = speed
		}
	case progressOutTime:
		seconds, ok := p.outSeconds(value)
		if !ok || p.duration <= 0 || p.report == nil {
			return
		}
		p.report(min(1, max(0, seconds/p.duration)), p.speed)
	}
}

// outSeconds is how far into the output ffmpeg has got. ffmpeg 8 reports no output time while it copies a
// subtitle stream, so the frame count stands in for it.
func (p *progressParser) outSeconds(outTime string) (float64, bool) {
	if micros, err := strconv.ParseFloat(outTime, 64); err == nil {
		return micros / microsPerSecond, true
	}
	if p.fps <= 0 || p.frames <= 0 {
		return 0, false
	}
	return float64(p.frames) / p.fps, true
}

func newProgressParser(job Job) progressParser {
	video, _ := job.Source.Video()
	return progressParser{duration: job.Source.Duration, fps: video.FramesPerSecond(), report: job.Progress}
}
