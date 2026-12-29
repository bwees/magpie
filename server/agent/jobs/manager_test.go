package jobs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"magpie/agent/encode"
	"magpie/agent/transfer"
	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	testDevice = "cuda:0"
	testETag   = `"7-64-1700000000"`
	waitFor    = 5 * time.Second
	pollEvery  = 5 * time.Millisecond

	sourceProbe = `{"format":{"duration":"60.0"},"packets":[{"pts_time":"60.0"}],"streams":[
		{"index":0,"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p"},
		{"index":1,"codec_type":"audio","codec_name":"aac"}]}`
	outputProbe = `{"format":{"duration":"60.2"},"packets":[{"pts_time":"60.2"}],"streams":[
		{"index":0,"codec_type":"video","codec_name":"hevc","pix_fmt":"p010le"},
		{"index":1,"codec_type":"audio","codec_name":"aac"}]}`
)

var sourceContent = bytes.Repeat([]byte("s"), 64)

// server stands in for the server's byte endpoints of one job.
type server struct {
	mu       sync.Mutex
	etag     string
	output   []byte
	ranges   []string
	hold     chan struct{}
	received chan struct{}
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/source"):
		s.mu.Lock()
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		etag, hold := s.etag, s.hold
		s.mu.Unlock()
		w.Header().Set("ETag", etag)
		if hold != nil && r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(sourceContent)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(sourceContent[:10])
			w.(http.Flusher).Flush()
			close(s.received)
			<-hold
			return
		}
		http.ServeContent(w, r, "source", time.Time{}, bytes.NewReader(sourceContent))
	case r.Method == http.MethodHead:
		s.mu.Lock()
		w.Header().Set(agentproto.HeaderUploadOffset, strconv.Itoa(len(s.output)))
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.output = append(s.output, body...)
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) uploaded() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output
}

// runner answers ffprobe and ffmpeg like a clean encode that writes outputSize bytes.
type runner struct {
	outputSize   int
	sourceHashes string
	outputHashes string
	encodeErr    error
	// brokenGPUDecode damages the output of an encode that decodes on the GPU.
	brokenGPUDecode bool
	damaged         bool
	encodes         []string
	// checking, when set, is closed once the decode check is halfway; the check then waits for hold.
	checking, hold chan struct{}
}

// checkHalfway is the decode check's progress through the 60 s source, at 12.5× realtime.
var checkHalfway = []string{"frame=720", "speed=12.5x", "out_time_us=30000000"}

func (r *runner) Run(_ context.Context, c encode.Command) (string, string, error) {
	line := c.String()
	switch {
	case strings.Contains(line, "packet=stream_index"):
		c.OnLine("0,0.0,0.0,60.0,K__")
	case c.Name == encode.DefaultFFprobe && strings.Contains(line, "output.mkv"):
		return outputProbe, "", nil
	case c.Name == encode.DefaultFFprobe:
		return sourceProbe, "", nil
	case strings.Contains(line, "streamhash") && strings.Contains(line, "output.mkv") && !r.damaged:
		return r.outputHashes, "", nil
	case strings.Contains(line, "streamhash") && strings.Contains(line, "output.mkv"):
		return "damaged", "", nil
	case strings.Contains(line, "streamhash"):
		return r.sourceHashes, "", nil
	case strings.Contains(line, "-xerror"):
		for _, progress := range checkHalfway {
			c.OnLine(progress)
		}
		if r.checking != nil {
			close(r.checking)
			<-r.hold
		}
	case strings.Contains(line, "-f matroska") && r.encodeErr != nil:
		return "", "", r.encodeErr
	case strings.Contains(line, "-f matroska"):
		r.encodes = append(r.encodes, line)
		r.damaged = r.brokenGPUDecode && strings.Contains(line, "-hwaccel")
		return "", "", os.WriteFile(c.Args[len(c.Args)-1], bytes.Repeat([]byte("o"), r.outputSize), filePerm)
	}
	return "", "", nil
}

type sender struct {
	mu      sync.Mutex
	results []agentproto.JobResult
}

func (s *sender) Send(_ context.Context, _ agentproto.MessageType, body any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results = append(s.results, body.(agentproto.JobResult))
	return nil
}

func (s *sender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.results)
}

func (s *sender) result(t *testing.T) agentproto.JobResult {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.results) > 0 {
			defer s.mu.Unlock()
			return s.results[0]
		}
		s.mu.Unlock()
		time.Sleep(pollEvery)
	}
	t.Fatal("no result reported")
	return agentproto.JobResult{}
}

type fixture struct {
	server  *server
	runner  *runner
	sender  *sender
	manager *Manager
	scratch string
	free    int64
	// gpuBroken fails the device's test after a failed job.
	gpuBroken bool
	cancel    context.CancelFunc
	done      chan struct{}
}

func newFixture(t *testing.T, scratch string) *fixture {
	t.Helper()
	f := &fixture{
		server:  &server{etag: testETag},
		runner:  &runner{outputSize: 32, sourceHashes: "0,a,SHA256=aa\n", outputHashes: "0,a,SHA256=aa\n"},
		sender:  &sender{},
		scratch: scratch,
		free:    1 << 30,
	}
	httpServer := httptest.NewServer(f.server)
	t.Cleanup(httpServer.Close)
	serverURL, _ := url.Parse(httpServer.URL)
	transfers := transfer.New(httpServer.Client(), serverURL)
	transfers.RetryWait = time.Millisecond
	f.manager = NewManager(Options{
		ScratchDir:  scratch,
		Transfers:   transfers,
		Encoder:     &encode.Encoder{Runner: f.runner, FFmpeg: encode.DefaultFFmpeg, FFprobe: encode.DefaultFFprobe},
		Whisper:     newTranscriber(t),
		ScratchFree: func() (int64, error) { return f.free, nil },
		DeviceWorks: func(context.Context, string) bool { return !f.gpuBroken },
		DirectRead:  func(s agentproto.SourceRef) encode.Input { return encode.Input{Path: transfers.SourceURL(s.URL)} },
	}, f.sender)
	f.manager.SetDevices([]agentproto.DeviceReport{{
		DeviceID: testDevice, Vendor: agentproto.VendorNVIDIA,
		Capabilities: []agentproto.CapabilityResult{{Capability: domain.CapEncHEVC10, OK: true}, {Capability: domain.CapWhisperVulkan, OK: true}},
	}})
	f.manager.Configure(agentproto.Welcome{Mode: agentproto.ModeDownloadFirst, Slots: map[string]int{testDevice: 1}})
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.done = cancel, make(chan struct{})
	go func() {
		defer close(f.done)
		f.manager.Run(ctx)
	}()
	t.Cleanup(f.stop)
	return f
}

func (f *fixture) stop() {
	f.cancel()
	<-f.done
}

func offer(id domain.JobID) agentproto.JobOffer {
	return agentproto.JobOffer{Spec: agentproto.JobSpec{
		Job: id, Kind: agentproto.KindTranscode, DeviceID: testDevice,
		Source: agentproto.SourceRef{URL: agentproto.SourcePath(id), Size: int64(len(sourceContent)), ETag: testETag},
		Transcode: &agentproto.TranscodeParams{
			Codec: "hevc", BitDepth: 10, Encoder: "hevc_nvenc", KeepAudio: []int{1}, KeepSubs: []int{}, MinSavingPct: 15,
		},
		OutputURL: agentproto.OutputPath(id), OutputName: string(id) + ".mkv",
	}}
}

func (f *fixture) accept(t *testing.T, o agentproto.JobOffer) {
	t.Helper()
	if ok, reason := f.manager.Offer(o); !ok {
		t.Fatalf("offer rejected: %s", reason)
	}
}

func TestAJobRunsFromDownloadToUpload(t *testing.T) {
	f := newFixture(t, t.TempDir())
	id := domain.NewID[domain.JobID]()

	f.accept(t, offer(id))
	result := f.sender.result(t)

	output := f.server.uploaded()
	sum := sha256.Sum256(output)
	if result.Outcome != agentproto.OutcomeUploaded || result.Verify.SHA256 != hex.EncodeToString(sum[:]) || len(output) != f.runner.outputSize {
		t.Fatalf("result = %+v with %d bytes uploaded", result, len(output))
	}
	if !result.Verify.DecodeOK || !result.Verify.StreamMapOK || !result.Verify.CopiedStreamsOK || result.Verify.OutputSize != int64(f.runner.outputSize) {
		t.Fatalf("report = %+v", result.Verify)
	}
	if _, err := os.Stat(filepath.Join(f.scratch, jobsDirName, string(id))); !os.IsNotExist(err) {
		t.Fatal("job scratch left behind")
	}
	if beats := f.manager.Heartbeats(); len(beats) != 0 {
		t.Fatalf("heartbeats = %+v, want the finished job gone", beats)
	}
}

// holdCheck runs a job until its decode check is halfway and returns its heartbeat there.
func (f *fixture) holdCheck(t *testing.T) agentproto.JobHeartbeat {
	t.Helper()
	f.runner.checking, f.runner.hold = make(chan struct{}), make(chan struct{})
	f.accept(t, offer(domain.NewID[domain.JobID]()))
	<-f.runner.checking
	beats := f.manager.Heartbeats()
	close(f.runner.hold)
	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeUploaded {
		t.Fatalf("result = %+v", result)
	}
	if len(beats) != 1 {
		t.Fatalf("heartbeats = %+v, want the job", beats)
	}
	return beats[0]
}

func TestTheOutputCheckReportsItsOwnStage(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.manager.Configure(agentproto.Welcome{
		Mode: agentproto.ModeDownloadFirst, Slots: map[string]int{testDevice: 1},
		Stages: []agentproto.Stage{agentproto.StageChecking, agentproto.StageEncoding, agentproto.StageFetching, agentproto.StageUploading},
	})

	beat := f.holdCheck(t)

	if beat.Stage != agentproto.StageChecking || beat.Progress != 0.5 || beat.Speed != 12.5 || beat.ETA != 2400*time.Millisecond {
		t.Fatalf("heartbeat = %+v, want CHECKING halfway at 12.5x with 2.4 s left", beat)
	}
}

// A server that predates CHECKING would cancel a job it heard of in that stage.
func TestAnOlderServerSeesTheCheckAsAFinishedEncode(t *testing.T) {
	f := newFixture(t, t.TempDir())

	beat := f.holdCheck(t)

	if beat.Stage != agentproto.StageEncoding || beat.Progress != 1 || beat.Speed != 0 || beat.ETA != 0 {
		t.Fatalf("heartbeat = %+v, want ENCODING at 100%%", beat)
	}
}

func TestASmallSavingIsNotWorthUploading(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.outputSize = len(sourceContent) * 91 / 100

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeNotWorthIt {
		t.Fatalf("result = %+v, want NOT_WORTH_IT", result)
	}
	if n := len(f.server.uploaded()); n != 0 {
		t.Fatalf("%d bytes uploaded, want none", n)
	}
}

// Seed 18, the agent's part.
func TestAnOutputFailingItsChecksIsNotUploaded(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.outputHashes = "0,a,SHA256=00\n"

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	result := f.sender.result(t)
	if result.Outcome != agentproto.OutcomeFailed || result.Error != agentproto.ErrorVerifyFailed || result.Verify.CopiedStreamsOK {
		t.Fatalf("result = %+v, want FAILED VERIFY_FAILED", result)
	}
	if n := len(f.server.uploaded()); n != 0 {
		t.Fatalf("%d bytes uploaded, want none", n)
	}
}

func TestACrashedEncodeSaysSo(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.encodeErr = encode.ErrCrashed

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeFailed || !result.Crashed {
		t.Fatalf("result = %+v, want FAILED and crashed", result)
	}
}

func (f *fixture) decodeOnGPU() {
	f.manager.SetDevices([]agentproto.DeviceReport{{
		DeviceID: testDevice, Vendor: agentproto.VendorNVIDIA,
		Capabilities: []agentproto.CapabilityResult{{Capability: domain.CapEncHEVC10, OK: true}, {Capability: domain.CapDecH2648, OK: true}, {Capability: domain.CapPipelineHEVC10, OK: true}},
	}})
}

func TestABadOutputIsEncodedAgainWithTheCPUDecoding(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.brokenGPUDecode = true
	f.decodeOnGPU()

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeUploaded {
		t.Fatalf("result = %+v, want the second output uploaded", result)
	}
	if encodes := f.runner.encodes; len(encodes) != 2 || !strings.Contains(encodes[0], "-hwaccel") || strings.Contains(encodes[1], "-hwaccel") {
		t.Fatalf("encodes = %q, want the GPU then the CPU decoding", encodes)
	}
}

func TestAnErrorOnABrokenGPUIsACrash(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.encodeErr, f.gpuBroken = errors.New("exit status 1"), true

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); !result.Crashed {
		t.Fatalf("result = %+v, want it marked as a crash", result)
	}
}

func TestABadOutputOfABrokenGPUIsACrash(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.runner.outputHashes, f.gpuBroken = "damaged", true
	f.decodeOnGPU()

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); !result.Crashed || len(f.runner.encodes) != 2 {
		t.Fatalf("result = %+v after %d encodes, want a crash after both", result, len(f.runner.encodes))
	}
}

// Seed 14, the agent's part.
func TestAChangedSourceFailsTheJob(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.server.etag = `"8-65-1700000001"`

	f.accept(t, offer(domain.NewID[domain.JobID]()))

	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeFailed || result.Error != agentproto.ErrorSourceChanged {
		t.Fatalf("result = %+v, want FAILED SOURCE_CHANGED", result)
	}
}

func TestOffersThatDontFitAreRejected(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.server.hold, f.server.received = make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(f.server.hold) })
	f.accept(t, offer(domain.NewID[domain.JobID]()))
	<-f.server.received

	av1 := offer(domain.NewID[domain.JobID]())
	av1.Spec.Transcode.Codec = "av1"
	prefetch := offer(domain.NewID[domain.JobID]())
	prefetch.Prefetch = true
	for _, tt := range []struct {
		name  string
		offer agentproto.JobOffer
		want  agentproto.RejectReason
	}{
		{"device busy", offer(domain.NewID[domain.JobID]()), agentproto.RejectDeviceBusy},
		{"capability", av1, agentproto.RejectCapability},
	} {
		if ok, reason := f.manager.Offer(tt.offer); ok || reason != tt.want {
			t.Errorf("%s: accepted %v reason %s, want %s", tt.name, ok, reason, tt.want)
		}
	}
	if ok, _ := f.manager.Offer(prefetch); !ok {
		t.Error("prefetch rejected next to one running job")
	}

	f.free = 0
	f.manager.Configure(agentproto.Welcome{Mode: agentproto.ModeDownloadFirst, Slots: map[string]int{testDevice: 4}})
	if ok, reason := f.manager.Offer(offer(domain.NewID[domain.JobID]())); ok || reason != agentproto.RejectNoScratch {
		t.Errorf("no scratch: accepted %v reason %s", ok, reason)
	}
	f.manager.Drain()
	if ok, reason := f.manager.Offer(offer(domain.NewID[domain.JobID]())); ok || reason != agentproto.RejectDraining {
		t.Errorf("draining: accepted %v reason %s", ok, reason)
	}
}

// An older server sends no Welcome after the startup tests, so it never sizes a device the Hello lacked.
func TestADeviceTheWelcomeDidntSizeTakesTheServersOffers(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.server.hold, f.server.received = make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(f.server.hold) })
	f.manager.Configure(agentproto.Welcome{Mode: agentproto.ModeDownloadFirst, Slots: map[string]int{}})

	if ok, reason := f.manager.Offer(offer(domain.NewID[domain.JobID]())); !ok {
		t.Fatalf("offer rejected as %s, want it left to the server's slot count", reason)
	}
}

func TestACancelledJobDropsItsScratchWithoutAResult(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.server.hold, f.server.received = make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(f.server.hold) })
	id := domain.NewID[domain.JobID]()
	f.accept(t, offer(id))
	<-f.server.received

	f.manager.Cancel(id)

	waitUntil(t, "the job to go", func() bool { return len(f.manager.Heartbeats()) == 0 })
	if _, err := os.Stat(filepath.Join(f.scratch, jobsDirName, string(id))); !os.IsNotExist(err) {
		t.Fatal("scratch kept after a cancel")
	}
	if n := f.sender.count(); n != 0 {
		t.Fatalf("%d results, want none", n)
	}
}

// Seed 13, the agent's part: a restart keeps the partial source, Hello lists it, and the download
// resumes at the bytes it has.
func TestARestartedAgentResumesItsDownload(t *testing.T) {
	scratch := t.TempDir()
	f := newFixture(t, scratch)
	f.server.hold, f.server.received = make(chan struct{}), make(chan struct{})
	id := domain.NewID[domain.JobID]()
	f.accept(t, offer(id))
	<-f.server.received
	waitUntil(t, "the first bytes on disk", func() bool {
		beats := f.manager.Heartbeats()
		return len(beats) == 1 && beats[0].Progress > 0
	})
	f.stop()
	close(f.server.hold)

	restarted := newFixture(t, scratch)
	resumable := restarted.manager.Resumable()
	if len(resumable) != 1 || resumable[0].Job != id || resumable[0].SourceETag != testETag || resumable[0].BytesHave == 0 || !resumable[0].Interrupted {
		t.Fatalf("resumable = %+v, want the interrupted job with its ETag and the bytes kept", resumable)
	}
	restarted.accept(t, offer(id))

	if result := restarted.sender.result(t); result.Outcome != agentproto.OutcomeUploaded {
		t.Fatalf("result = %+v", result)
	}
	if first := restarted.server.ranges[0]; first != "bytes="+strconv.FormatInt(resumable[0].BytesHave, 10)+"-" {
		t.Fatalf("first Range = %q, want a resume from %d", first, resumable[0].BytesHave)
	}
}

func TestAPrefetchedJobWaitsForStart(t *testing.T) {
	f := newFixture(t, t.TempDir())
	o := offer(domain.NewID[domain.JobID]())
	o.Prefetch = true

	f.accept(t, o)
	waitUntil(t, "the source to be fetched", func() bool {
		beats := f.manager.Heartbeats()
		return len(beats) == 1 && beats[0].Stage == agentproto.StageFetching && beats[0].Progress == 1
	})
	if f.sender.count() != 0 {
		t.Fatal("a prefetched job encoded before Start")
	}

	f.manager.Start(o.Spec.Job)

	if result := f.sender.result(t); result.Outcome != agentproto.OutcomeUploaded {
		t.Fatalf("result = %+v", result)
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(pollEvery)
	}
}
