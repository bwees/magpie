package whisper

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"magpie/agent/encode"
	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	testModel  = domain.WhisperModelLargeV3Turbo
	modelBytes = "model weights"

	// 40 s of silence is two chunks, the second from 17.15 s.
	audioSeconds   = 40
	parakeetOutput = `Processing file: /scratch/chunk-0000.wav
  [ 0] id= 1922 frame= 96 dur_idx= 2 dur_val= 2 p=0.9485 plog=-0.0529 t0= 768 t1= 784 word_start=true "▁Hel"
  [ 1] id= 1103 frame= 99 dur_idx= 3 dur_val= 3 p=0.9997 plog=-0.0003 t0= 792 t1= 816 word_start=false "lo"
  [ 2] id= 7877 frame=103 dur_idx= 1 dur_val= 1 p=0.7110 plog=-0.3410 t0= 824 t1= 824 word_start=false "."
Processing file: /scratch/chunk-0001.wav
  [ 0] id=  962 frame= 26 dur_idx= 4 dur_val= 4 p=0.7933 plog=-0.2315 t0= 200 t1= 300 word_start=true "▁there"
`
	parakeetSubtitle = "1\n00:00:11,680 --> 00:00:12,740\nHello.\n\n2\n00:00:23,150 --> 00:00:24,650\nthere\n\n"

	// Whisper's own guess, its segment offsets, is wrong here, and DTW puts the first token in the
	// silence before the speech.
	whisperOutput = `{"transcription": [{"offsets": {"from": 0, "to": 1000}, "text": " hello", "tokens": [
		{"text": "[_BEG_]", "t_dtw": -1}, {"text": " ", "t_dtw": 10}, {"text": "hel", "t_dtw": 380}, {"text": "lo", "t_dtw": 450}]}]}`
)

// runner answers ffmpeg by writing silence, parakeet-cli by listing tokens and whisper-cli by writing
// its JSON next to each file.
type runner struct {
	mu       sync.Mutex
	commands []encode.Command
	failOn   string
}

func (r *runner) Run(_ context.Context, c encode.Command) (string, string, error) {
	r.mu.Lock()
	r.commands = append(r.commands, c)
	r.mu.Unlock()
	if c.Name == r.failOn {
		return "", "something broke\nlast words", errors.New("exit status 1")
	}
	switch c.Name {
	case encode.DefaultFFmpeg:
		return "", "", os.WriteFile(c.Args[len(c.Args)-1], make([]byte, audioSeconds*bytesPerSecond), outputPerm)
	case DefaultParakeet:
		c.OnLine("Hello.")
		c.OnLine(" there")
		return "", parakeetOutput, nil
	case DefaultWhisper:
		for _, arg := range c.Args {
			if strings.HasSuffix(arg, ".wav") {
				if err := os.WriteFile(arg+jsonExtension, []byte(whisperOutput), outputPerm); err != nil {
					return "", "", err
				}
				c.OnLine("[00:00:00.000 --> 00:00:01.000]  hello")
			}
		}
	}
	return "", "", nil
}

func (r *runner) command(name string) encode.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.commands {
		if c.Name == name {
			return c
		}
	}
	return encode.Command{}
}

// modelServer serves the model files and counts how often each was fetched.
func modelServer(t *testing.T) (*httptest.Server, map[string]int) {
	t.Helper()
	fetched := map[string]int{}
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fetched[r.URL.Path]++
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "ggml-"+testModel+".bin"):
			_, _ = w.Write([]byte(modelBytes))
		case strings.HasSuffix(r.URL.Path, "parakeet.bin"):
			_, _ = w.Write([]byte(modelBytes))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, fetched
}

func newTranscriber(t *testing.T) (*Transcriber, *runner, map[string]int) {
	t.Helper()
	server, fetched := modelServer(t)
	models := &Models{Dir: filepath.Join(t.TempDir(), "models"), ModelsURL: server.URL + "/models", ParakeetURL: server.URL + "/parakeet.bin", Client: server.Client()}
	r := &runner{}
	return &Transcriber{Runner: r, FFmpeg: encode.DefaultFFmpeg, Whisper: DefaultWhisper, ParakeetCLI: DefaultParakeet, Models: models}, r, fetched
}

func testJob(t *testing.T, model string, offset float64, progress func(float64)) Job {
	t.Helper()
	dir := t.TempDir()
	return Job{
		Params:   agentproto.WhisperParams{Language: "en", AudioStream: 1, StartOffsetSec: offset, Model: model},
		Device:   nvidia,
		Input:    encode.Input{Path: filepath.Join(dir, "source")},
		Duration: audioSeconds,
		Dir:      dir,
		Output:   filepath.Join(dir, "output.srt"),
		Progress: progress,
	}
}

var nvidia = agentproto.DeviceReport{DeviceID: "cuda:1", Vendor: agentproto.VendorNVIDIA}

// Seed 26, the agent's part.
func TestParakeetCuesTakeTheirChunksStartAndTheAudioOffset(t *testing.T) {
	transcriber, r, fetched := newTranscriber(t)
	var progress []float64
	job := testJob(t, domain.WhisperModelParakeet, 4.0, func(f float64) { progress = append(progress, f) })

	if got := transcribe(t, transcriber, job); got != parakeetSubtitle {
		t.Fatalf("subtitle = %q, want %q", got, parakeetSubtitle)
	}
	wantArgs(t, r.command(encode.DefaultFFmpeg), "-i "+job.Input.Path, "-map 0:1", "-ac 1", "-ar 16000", "-f s16le")
	wantArgs(t, r.command(DefaultParakeet), "-m "+filepath.Join(transcriber.Models.Dir, "parakeet.bin"), "-ps", "-dev 1")
	secondChunk := 17.15
	if want := []float64{secondChunk / audioSeconds, 1}; !slices.Equal(progress, want) {
		t.Errorf("progress = %v, want %v", progress, want)
	}

	transcribe(t, transcriber, testJob(t, domain.WhisperModelParakeet, 0, nil))
	if n := fetched["/parakeet.bin"]; n != 1 {
		t.Errorf("the model was fetched %d times, want once", n)
	}
}

func TestWhisperCuesTakeTheirTimesFromTheAudio(t *testing.T) {
	transcriber, r, _ := newTranscriber(t)

	got := transcribe(t, transcriber, testJob(t, testModel, 0, nil))

	want := "1\n00:00:03,800 --> 00:00:05,000\nhello\n\n2\n00:00:20,950 --> 00:00:22,150\nhello\n\n"
	if got != want {
		t.Fatalf("subtitle = %q, want %q", got, want)
	}
	model := filepath.Join(transcriber.Models.Dir, "ggml-"+testModel+".bin")
	wantArgs(t, r.command(DefaultWhisper), "-m "+model, "-l en", "-nfa -dtw large.v3.turbo", "-mc 0", "-dev 1")
}

func transcribe(t *testing.T, transcriber *Transcriber, job Job) string {
	t.Helper()
	if err := transcriber.Transcribe(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(job.Output)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func wantArgs(t *testing.T, command encode.Command, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(command.String(), want) {
			t.Errorf("%q lacks %q", command, want)
		}
	}
}

func TestDeviceArgs(t *testing.T) {
	cases := []struct {
		device agentproto.DeviceReport
		want   []string
	}{
		{nvidia, []string{"-dev", "1"}},
		{agentproto.DeviceReport{DeviceID: "/dev/dri/renderD129", Vendor: agentproto.VendorIntel}, []string{"-dev", "1"}},
		{agentproto.DeviceReport{DeviceID: "cpu", Vendor: agentproto.VendorCPU}, []string{"-ng"}},
	}
	for _, c := range cases {
		if got := deviceArgs(c.device); !slices.Equal(got, c.want) {
			t.Errorf("deviceArgs(%s) = %v, want %v", c.device.DeviceID, got, c.want)
		}
	}
}

func TestAFailureNamesItsLastLine(t *testing.T) {
	transcriber, r, _ := newTranscriber(t)
	r.failOn = DefaultParakeet
	err := transcriber.Transcribe(context.Background(), testJob(t, domain.WhisperModelParakeet, 0, nil))
	if err == nil || !strings.Contains(err.Error(), "last words") {
		t.Fatalf("err = %v, want the program's last line", err)
	}
}

func TestUnknownModelNameIsRefused(t *testing.T) {
	models := NewModels(t.TempDir())
	if _, err := models.Model(context.Background(), "../etc/passwd"); !errors.Is(err, ErrUnknownModel) {
		t.Fatalf("err = %v, want ErrUnknownModel", err)
	}
}
