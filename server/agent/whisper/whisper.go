// Package whisper runs a Whisper job on the agent: it extracts the chosen audio track as 16 kHz mono
// PCM, splits it at pauses, transcribes it with the job's model, Whisper or Parakeet, and shifts every
// cue by the audio's start offset. Cue times always come from the audio: the timestamps Whisper writes
// are guesses that can drift by 20 s.
// Spec: docs/spec/contexts/transcode.md#agent-side-job-run, step 5.
package whisper

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"magpie/agent/encode"
	"magpie/internal/agentproto"
	"magpie/internal/domain"
	"magpie/internal/utils/srt"
)

const (
	DefaultWhisper = "whisper-cli"

	audioName  = "audio.pcm"
	outputPerm = 0o640

	monoAudio     = "1"
	pcm16         = "s16le"
	jsonExtension = ".json"

	cudaPrefix       = "cuda:"
	renderNodePrefix = "/dev/dri/renderD"
	// firstRenderNode is renderD128, the first GPU's render node; Vulkan numbers devices from 0.
	firstRenderNode = 128

	// whisper.cpp gives DTW times in hundredths of a second, and noTime to a token without one.
	dtwTick = 10 * time.Millisecond
	noTime  = -1
	// strayPause from the rest of its segment marks a token DTW put in the wrong place.
	strayPause = 2 * time.Second
)

// Transcriber runs ffmpeg and whisper.cpp's programs. Tests replace the Runner with recorded answers.
type Transcriber struct {
	Runner      encode.Runner
	FFmpeg      string
	Whisper     string
	ParakeetCLI string
	Models      *Models
}

func New(models *Models) *Transcriber {
	return &Transcriber{Runner: encode.ExecRunner{}, FFmpeg: encode.DefaultFFmpeg, Whisper: DefaultWhisper, ParakeetCLI: DefaultParakeet, Models: models}
}

// Job is one transcription.
type Job struct {
	Params agentproto.WhisperParams
	Device agentproto.DeviceReport
	Input  encode.Input
	// Duration is the source's length in seconds, for progress.
	Duration float64
	// Dir holds the extracted audio, its chunks and whisper.cpp's own output.
	Dir    string
	Output string
	// Progress receives the share of the audio transcribed.
	Progress func(fraction float64)
}

// Transcribe writes the job's subtitle to Output.
func (t *Transcriber) Transcribe(ctx context.Context, job Job) error {
	audio := filepath.Join(job.Dir, audioName)
	if _, _, err := t.run(ctx, encode.Command{Name: t.FFmpeg, Args: extractArgs(job, audio)}); err != nil {
		return fmt.Errorf("extracting audio stream %d: %w", job.Params.AudioStream, err)
	}
	chunks, err := splitFile(audio, job.Dir)
	if err != nil {
		return fmt.Errorf("splitting the audio: %w", err)
	}
	engine := t.whisper
	if job.Params.Model == domain.WhisperModelParakeet {
		engine = t.parakeet
	}
	cues, err := engine(ctx, job, chunks)
	if err != nil {
		return err
	}
	offset := time.Duration(job.Params.StartOffsetSec * float64(time.Second))
	return os.WriteFile(job.Output, srt.Format(srt.Shift(cues, offset)), outputPerm)
}

func splitFile(path, dir string) ([]chunk, error) {
	pcm, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = pcm.Close() }()
	return split(pcm, dir)
}

func (t *Transcriber) run(ctx context.Context, cmd encode.Command) (string, string, error) {
	stdout, stderr, err := t.Runner.Run(ctx, cmd)
	if err != nil {
		err = fmt.Errorf("%s: %w: %s", cmd.Name, err, lastLine(stderr))
	}
	return stdout, stderr, err
}

// whisper transcribes with whisper.cpp, and takes each segment's times from the attention its tokens
// paid to the audio (DTW). Chunks don't see each other's text, so one bad chunk can't spoil the next.
func (t *Transcriber) whisper(ctx context.Context, job Job, chunks []chunk) ([]srt.Cue, error) {
	model, err := t.Models.Model(ctx, job.Params.Model)
	if err != nil {
		return nil, err
	}
	done := 0
	_, _, err = t.run(ctx, encode.Command{
		Name: t.Whisper,
		Args: append(transcribeArgs(job, model), paths(chunks)...),
		OnLine: func(string) {
			for done < len(chunks) && exists(chunks[done].path+jsonExtension) {
				done++
			}
			job.report(chunks, done)
		},
	})
	if err != nil {
		return nil, err
	}
	var cues []srt.Cue
	for _, c := range chunks {
		raw, err := os.ReadFile(c.path + jsonExtension)
		if err != nil {
			return nil, err
		}
		heard, err := whisperCues(raw)
		if err != nil {
			return nil, fmt.Errorf("reading whisper.cpp's output: %w", err)
		}
		cues = append(cues, srt.Shift(heard, c.start)...)
	}
	return linger(cues), nil
}

func whisperCues(raw []byte) ([]srt.Cue, error) {
	var output struct {
		Transcription []struct {
			Text   string `json:"text"`
			Tokens []struct {
				DTW int64 `json:"t_dtw"`
			} `json:"tokens"`
		} `json:"transcription"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, err
	}
	var cues []srt.Cue
	for _, segment := range output.Transcription {
		var times []time.Duration
		for _, token := range segment.Tokens {
			if token.DTW != noTime {
				times = append(times, time.Duration(token.DTW)*dtwTick)
			}
		}
		if text := strings.TrimSpace(segment.Text); text != "" && len(times) > 0 {
			times = withoutStrays(times)
			cues = append(cues, srt.Cue{Start: times[0], End: times[len(times)-1], Text: text})
		}
	}
	return cues, nil
}

// withoutStrays sorts a segment's token times and drops its first or last ones while a pause separates
// them from the rest: DTW puts a word next to music or silence anywhere in it.
func withoutStrays(times []time.Duration) []time.Duration {
	slices.Sort(times)
	for len(times) > 1 && times[1]-times[0] >= strayPause {
		times = times[1:]
	}
	for last := len(times) - 1; last > 0 && times[last]-times[last-1] >= strayPause; last-- {
		times = times[:last]
	}
	return times
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func paths(chunks []chunk) []string {
	files := make([]string, 0, len(chunks))
	for _, c := range chunks {
		files = append(files, c.path)
	}
	return files
}

// report gives the share of the audio before the first chunk that isn't done.
func (j Job) report(chunks []chunk, done int) {
	if j.Progress == nil || j.Duration <= 0 {
		return
	}
	fraction := 1.0
	if done < len(chunks) {
		fraction = min(chunks[done].start.Seconds()/j.Duration, 1)
	}
	j.Progress(fraction)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func extractArgs(job Job, audio string) []string {
	args := append([]string{"-hide_banner", "-nostdin", "-v", "error"}, job.Input.Args...)
	return append(args, "-i", job.Input.Path, "-map", "0:"+strconv.Itoa(job.Params.AudioStream), "-vn",
		"-ac", monoAudio, "-ar", strconv.Itoa(sampleRate), "-f", pcm16, "-y", audio)
}

// transcribeArgs turns flash attention off, because whisper.cpp can't compute DTW times with it.
func transcribeArgs(job Job, model string) []string {
	args := []string{
		"-m", model, "-l", string(job.Params.Language),
		"-nfa", "-dtw", strings.ReplaceAll(job.Params.Model, "-", "."), "-mc", "0", "-ojf", "-np",
	}
	return append(args, deviceArgs(job.Device)...)
}

// deviceArgs picks the GPU whisper.cpp runs on. Vulkan numbers devices from 0 in the order the render
// nodes and CUDA indexes have; the CPU device runs without a GPU.
func deviceArgs(device agentproto.DeviceReport) []string {
	if device.Vendor == agentproto.VendorCPU {
		return []string{"-ng"}
	}
	if index, ok := strings.CutPrefix(device.DeviceID, cudaPrefix); ok {
		return []string{"-dev", index}
	}
	if node, ok := strings.CutPrefix(device.DeviceID, renderNodePrefix); ok {
		if n, err := strconv.Atoi(node); err == nil {
			return []string{"-dev", strconv.Itoa(n - firstRenderNode)}
		}
	}
	return nil
}
