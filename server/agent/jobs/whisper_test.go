package jobs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"magpie/agent/encode"
	"magpie/agent/whisper"
	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	token     = `  [ 0] id= 1922 frame= 12 dur_idx= 2 dur_val= 2 p=0.9485 plog=-0.0529 t0= 100 t1= 150 word_start=true "▁Hello"`
	shiftedBy = 4.0
	shifted   = "1\n00:00:05,000 --> 00:00:06,000\nHello\n\n"
)

// whisperRunner answers ffmpeg's audio extraction and parakeet-cli like a clean transcription.
type whisperRunner struct{}

func (whisperRunner) Run(_ context.Context, c encode.Command) (string, string, error) {
	if c.Name == whisper.DefaultParakeet {
		return "", token, nil
	}
	return "", "", os.WriteFile(c.Args[len(c.Args)-1], []byte("RIFF"), filePerm)
}

// newTranscriber runs with fake programs and a model already on disk, so nothing is downloaded.
func newTranscriber(t *testing.T) *whisper.Transcriber {
	t.Helper()
	models := whisper.NewModels(t.TempDir())
	if err := os.WriteFile(filepath.Join(models.Dir, filepath.Base(models.ParakeetURL)), []byte("weights"), filePerm); err != nil {
		t.Fatal(err)
	}
	return &whisper.Transcriber{Runner: whisperRunner{}, FFmpeg: encode.DefaultFFmpeg, ParakeetCLI: whisper.DefaultParakeet, Models: models}
}

func whisperOffer(id domain.JobID) agentproto.JobOffer {
	return agentproto.JobOffer{Spec: agentproto.JobSpec{
		Job: id, Kind: agentproto.KindWhisper, DeviceID: testDevice,
		Source:    agentproto.SourceRef{URL: agentproto.SourcePath(id), Size: int64(len(sourceContent)), ETag: testETag},
		Whisper:   &agentproto.WhisperParams{Language: "en", AudioStream: 1, StartOffsetSec: shiftedBy, Model: domain.WhisperModelParakeet},
		OutputURL: agentproto.OutputPath(id), OutputName: string(id) + ".srt",
	}}
}

func TestAWhisperJobUploadsTheShiftedSubtitle(t *testing.T) {
	f := newFixture(t, t.TempDir())

	f.accept(t, whisperOffer(domain.NewID[domain.JobID]()))
	result := f.sender.result(t)

	if result.Outcome != agentproto.OutcomeUploaded || result.Verify.OutputSize != int64(len(shifted)) || result.Verify.SHA256 == "" {
		t.Fatalf("result = %+v", result)
	}
	if got := string(f.server.uploaded()); got != shifted {
		t.Fatalf("uploaded %q, want %q", got, shifted)
	}
}

func TestAWhisperJobNeedsAWhisperDevice(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.manager.SetDevices([]agentproto.DeviceReport{{
		DeviceID: testDevice, Vendor: agentproto.VendorNVIDIA,
		Capabilities: []agentproto.CapabilityResult{{Capability: domain.CapEncHEVC10, OK: true}},
	}})

	if ok, reason := f.manager.Offer(whisperOffer(domain.NewID[domain.JobID]())); ok || reason != agentproto.RejectCapability {
		t.Fatalf("accepted %v reason %s, want a CAPABILITY reject", ok, reason)
	}
}
