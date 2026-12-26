package transcode_test

import (
	"io"
	"net/http"
	"os"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"magpie/internal/app"
	"magpie/internal/apptest"
	"magpie/internal/config"
	"magpie/internal/domain"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/web"
)

const (
	// stalledSourceSize is far more than the socket buffers hold, so the download blocks mid-response.
	stalledSourceSize = 256 << 20
	stalledOutputSize = 1 << 20

	// goroutineStacks asks the goroutine profile for every stack with its wait reason.
	goroutineProfile = "goroutine"
	goroutineStacks  = 2
	networkWait      = "[IO wait"
	downloadWrite    = "(*countingWriter).Write"
	uploadRead       = "contextReader.Read"

	// shortServerTimeout stands in for the server's read and write timeouts and shortIdle for
	// TransferIdleTimeout. Each agentPause outlasts the first but not the second, and slowPauses of them
	// outlast both.
	shortServerTimeout = 100 * time.Millisecond
	shortIdle          = 4 * shortServerTimeout
	agentPause         = 2 * shortServerTimeout
	slowPauses         = 3
	// slowReadChunk is large enough for the kernel to open the window of the server again after each read.
	slowReadChunk = 4 << 20
)

var (
	partialUpload = []byte("the first bytes of the output")
	uploadPiece   = []byte("a piece of the output")
)

func TestStopBreaksOffAStalledDownload(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	if err := os.Truncate(file.Path, stalledSourceSize); err != nil {
		t.Fatal(err)
	}

	f.request(a.id, http.MethodGet, spec.Source.URL, nil, nil)
	f.stalledIn(downloadWrite)
	a.answersClose()
	f.lifetime.Stop()

	f.transferEnds()
}

func TestStopBreaksOffAStalledUpload(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)

	body, agent := io.Pipe()
	t.Cleanup(func() { _ = agent.Close() })
	go f.stalledPut(a.id, spec.Job, body)
	if _, err := agent.Write(partialUpload); err != nil {
		t.Fatal(err)
	}
	f.stalledIn(uploadRead)
	a.answersClose()
	f.lifetime.Stop()

	f.transferEnds()
}

// The test kit stops the server at the end, and fails the test if a request is still open after 20 seconds.
func TestTheServerStopsWithoutAWaitForATransfer(t *testing.T) {
	f := newFixture(t)
	a, spec := f.leaseLargeSource()
	f.open(a.id, http.MethodGet, spec.Source.URL, nil, nil)
	f.stalledIn(downloadWrite)
	a.answersClose()
}

func TestASlowDownloadThatKeepsMovingFinishes(t *testing.T) {
	f := startFixture(t, withShortServerTimeouts)
	f.transfers.Idle = shortIdle
	a, spec := f.leaseLargeSource()

	resp := f.request(a.id, http.MethodGet, spec.Source.URL, nil, nil)
	for range slowPauses {
		f.stalledIn(downloadWrite)
		time.Sleep(agentPause)
		if _, err := io.CopyN(io.Discard, resp.Body, slowReadChunk); err != nil {
			t.Fatalf("download stopped after a pause: %v", err)
		}
	}

	rest, err := io.Copy(io.Discard, resp.Body)
	if got := rest + slowPauses*slowReadChunk; err != nil || got != stalledSourceSize {
		t.Fatalf("downloaded %d of %d bytes: %v", got, stalledSourceSize, err)
	}
}

func TestADownloadThatStopsMovingIsCutAfterTheIdleTimeout(t *testing.T) {
	f := newFixture(t)
	f.transfers.Idle = shortIdle
	a, spec := f.leaseLargeSource()

	f.request(a.id, http.MethodGet, spec.Source.URL, nil, nil)
	f.stalledIn(downloadWrite)

	f.transferEnds()
}

func TestAnUploadThatStopsMovingIsCutAfterTheIdleTimeout(t *testing.T) {
	f := newFixture(t)
	f.transfers.Idle = shortIdle
	a, spec := f.leaseLargeSource()

	body, agent := io.Pipe()
	t.Cleanup(func() { _ = agent.Close() })
	go f.stalledPut(a.id, spec.Job, body)
	if _, err := agent.Write(partialUpload); err != nil {
		t.Fatal(err)
	}
	f.stalledIn(uploadRead)

	f.transferEnds()
}

func TestASlowUploadThatKeepsMovingFinishes(t *testing.T) {
	f := startFixture(t, withShortServerTimeouts)
	f.transfers.Idle = shortIdle
	a, spec := f.leaseLargeSource()

	body, agent := io.Pipe()
	answered := make(chan *http.Response, 1)
	go func() {
		resp, err := f.putStream(a.id, spec.Job, body, slowPauses*len(uploadPiece))
		if err != nil {
			t.Error(err)
		}
		answered <- resp
	}()
	for range slowPauses {
		if _, err := agent.Write(uploadPiece); err != nil {
			t.Fatalf("upload stopped after a pause: %v", err)
		}
		f.stalledIn(uploadRead)
		time.Sleep(agentPause)
	}
	_ = agent.Close()

	resp := <-answered
	if resp == nil {
		t.FailNow()
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("upload = %d: %s", resp.StatusCode, readAll(t, resp))
	}
}

// withShortServerTimeouts is apptest.New with short time limits of the web server, and without a sign-in.
func withShortServerTimeouts(t testing.TB, constructors ...any) *apptest.App {
	build := func(c config.Config) gusset.App {
		return gusset.App{Modules: []gusset.Module{web.Module(c.Web), app.Storage, {Name: "test", Layers: gusset.Layers{
			"test": append([]any{services.NewBase}, constructors...),
		}}}}
	}
	configure := func(c *config.Config) {
		apptest.Configure(t)(c)
		c.Web.ReadTimeout, c.Web.WriteTimeout = shortServerTimeout, shortServerTimeout
	}
	return &apptest.App{App: gussettest.New(t, build, gussettest.Options[config.Config]{Config: configure})}
}

func blockedOnNetwork(t *testing.T, fn string) bool {
	t.Helper()
	var dump strings.Builder
	if err := pprof.Lookup(goroutineProfile).WriteTo(&dump, goroutineStacks); err != nil {
		t.Fatal(err)
	}
	for stack := range strings.SplitSeq(dump.String(), "\n\n") {
		if strings.Contains(stack, networkWait) && strings.Contains(stack, fn) {
			return true
		}
	}
	return false
}
