package transcode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	acquisitionapi "magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	catalogtest "magpie/internal/catalog/api/contracttest"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	librarytest "magpie/internal/library/api/contracttest"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"
	"magpie/internal/transcode/api"
	"magpie/internal/transcode/api/agentproto"

	"github.com/bwees/gusset"
)

const (
	eventuallyWithin = 5 * time.Second
	eventuallyEvery  = 5 * time.Millisecond

	movieMbps   = 12
	movieWidth  = 1920
	movieHeight = 1080
	movieLength = 2 * time.Hour
)

type fixture struct {
	t         *testing.T
	app       *apptest.App
	db        *db.DB
	store     *settings.Store
	service   *AgentService
	jobs      *JobService
	hub       *AgentHub
	transfers *Transfers
	gate      *TransferGate
	lifetime  *Lifetime
	library   *librarytest.Fake
	catalog   *catalogtest.Fake
	prober    *testProber
	events    *recorder
	root      string
}

// newFixture has no Loop, so that a test decides when the scheduler runs.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	return startFixture(t, apptest.New, NewController)
}

// startFixture starts Transcode without its admin routes. extra has more constructors.
func startFixture(t *testing.T, start func(testing.TB, []db.MigrationSet, ...any) *apptest.App, extra ...any) *fixture {
	t.Helper()
	f := &fixture{
		t: t, library: librarytest.NewFake(librarytest.Fixture{}), catalog: catalogtest.NewFake(catalogtest.Fixture{}),
		prober: &testProber{infos: map[string]libraryapi.MediaInfo{}, videoEnds: map[string]time.Duration{}}, events: &recorder{}, root: t.TempDir(),
	}
	f.app = start(t, []db.MigrationSet{Migrations()}, append([]any{
		NewAgentRepository, NewJobRepository, NewAgentHub, NewTransferGate, NewLifetime, NewWake, apptest.Value(DefaultTimings),
		NewAgentService, NewJobService, NewAgentSocket, NewTransfers,
		apptest.Value(f.library), apptest.Value(f.catalog), apptest.Value(f.prober), apptest.Value(f.events), apptest.Value(osFileStat{}),
	}, extra...)...)
	f.db, f.store, f.lifetime = f.app.DB(), f.app.Get[*settings.Store](), f.app.Get[*Lifetime]()
	f.service, f.jobs, f.transfers = f.app.Get[*AgentService](), f.app.Get[*JobService](), f.app.Get[*Transfers]()
	f.hub, f.gate = f.app.Get[*AgentHub](), f.app.Get[*TransferGate]()
	f.knownEncoder(agentproto.CapEncHEVC10)
	return f
}

// recorder keeps the events in the transaction of the publisher, so a test that sees the new state of a job
// also finds its events.
type recorder struct {
	mu     sync.Mutex
	events []any
}

func (r *recorder) RegisterHandlers(h *gusset.Handlers) { h.AnyEvent(r.record) }

func (r *recorder) record(_ context.Context, event any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
	return nil
}

// published lists the events of one type, in publish order.
func (f *fixture) published[T any]() []T {
	f.events.mu.Lock()
	defer f.events.mu.Unlock()
	events := []T{}
	for _, event := range f.events.events {
		if e, ok := event.(T); ok {
			events = append(events, e)
		}
	}
	return events
}

// osFileStat is the disk adapter's FileStat, which the transcode package can't import.
type osFileStat struct{}

func (osFileStat) Stat(path string) (FileInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return FileInfo{}, err
	}
	info := FileInfo{Size: fi.Size(), ModTime: fi.ModTime()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		info.Device, info.Inode = uint64(st.Dev), st.Ino
	}
	return info, nil
}

type testProber struct {
	mu    sync.Mutex
	infos map[string]libraryapi.MediaInfo
	// videoEnds holds the files whose video ends before the file does.
	videoEnds map[string]time.Duration
}

func (p *testProber) set(path string, info libraryapi.MediaInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.infos[path] = info
}

// setMissing is set for a path without media info.
func (p *testProber) setMissing(path string, info libraryapi.MediaInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.infos[path]; !ok {
		p.infos[path] = info
	}
}

func (p *testProber) forget(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.infos, path)
}

func (p *testProber) Probe(_ context.Context, path string) (libraryapi.MediaInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	info, ok := p.infos[path]
	if !ok {
		return libraryapi.MediaInfo{}, fmt.Errorf("probe %s: %w", path, fs.ErrNotExist)
	}
	return info, nil
}

func (p *testProber) VideoEnd(ctx context.Context, path string) (time.Duration, error) {
	info, err := p.Probe(ctx, path)
	p.mu.Lock()
	defer p.mu.Unlock()
	if end, ok := p.videoEnds[path]; ok {
		return end, err
	}
	return info.Duration.Std(), err
}

// knownEncoder records that some agent once passed the capability. The fixture starts with HEVC, so
// files queue before a test agent connects.
func (f *fixture) knownEncoder(c agentproto.Capability) {
	f.t.Helper()
	row := passedCapabilityRow{Capability: c, AgentID: domain.NewID[domain.AgentID](), PassedAt: testStart}
	if err := f.db.Write(context.Background(), func(ctx context.Context) error { return f.db.Conn(ctx).Create(&row).Error }); err != nil {
		f.t.Fatal(err)
	}
}

// setPolicy changes the stored policy, as Settings → Transcode would.
func (f *fixture) setPolicy(change func(*Policy)) {
	f.t.Helper()
	policy, err := policyKey.Get(context.Background(), f.store)
	if err != nil {
		f.t.Fatal(err)
	}
	policy.CapsMbps = maps.Clone(policy.CapsMbps)
	change(&policy)
	if err := f.jobs.UpdatePolicy(context.Background(), policy); err != nil {
		f.t.Fatal(err)
	}
}

// settle waits for the jobs that are due and the work that they leave for after their commit.
func (f *fixture) settle() {
	f.t.Helper()
	f.app.Settle()
	f.lifetime.Wait()
}

// sourceFile is a library file on disk in the fixture's root folder.
type sourceFile struct {
	libraryapi.MediaFile
	content []byte
}

func h264Movie(size int64) libraryapi.MediaInfo {
	return libraryapi.MediaInfo{
		Container:   "matroska,webm",
		Duration:    domain.Duration(movieLength),
		BitrateKbps: movieMbps * kbpsPerMbps,
		Width:       movieWidth,
		Height:      movieHeight,
		HDR:         libraryapi.HDRNone,
		Streams: []libraryapi.Stream{
			{Index: 0, Kind: libraryapi.StreamVideo, Codec: "h264", BitDepth: 8},
			{Index: 1, Kind: libraryapi.StreamAudio, Codec: "eac3", Language: "en"},
			{Index: 2, Kind: libraryapi.StreamAudio, Codec: "aac", Language: "ja"},
			{Index: 3, Kind: libraryapi.StreamSubtitle, Codec: "subrip", Language: "en"},
		},
	}
}

// addFile writes a movie to disk and puts it in the fake library.
func (f *fixture) addFile(info libraryapi.MediaInfo) sourceFile {
	f.t.Helper()
	id := domain.NewID[domain.MediaFileID]()
	content := bytes.Repeat([]byte("source "+string(id)+"\n"), 64)
	path := filepath.Join(f.root, "Movie (2021)", string(id)+".mkv")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		f.t.Fatal(err)
	}
	title := catalogapi.Title{ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindMovie, Name: "Movie", Year: 2021}
	f.catalog.PutTitle(title)
	file := libraryapi.MediaFile{
		ID: id, Title: title.ID, Episodes: []domain.EpisodeRef{}, RootFolder: f.root, Path: path,
		Size: int64(len(content)), MediaInfo: info, Origin: domain.OriginDownload, ImportedAt: testStart,
	}
	f.library.Put(librarytest.StoredFile{File: file, ETag: "library-" + string(id)})
	f.prober.set(path, info)
	return sourceFile{MediaFile: file, content: content}
}

// replaceSource writes new bytes over the file, as an upgrade or a tag edit would.
func (f *fixture) replaceSource(file sourceFile) {
	f.t.Helper()
	if err := os.WriteFile(file.Path, append(file.content, []byte("changed\n")...), 0o644); err != nil {
		f.t.Fatal(err)
	}
	stored := librarytest.StoredFile{File: file.MediaFile, ETag: "library-changed-" + string(file.ID)}
	f.library.Put(stored)
}

func (f *fixture) cutoff(file sourceFile, origin domain.Origin) {
	f.t.Helper()
	f.deliver(acquisitionapi.CutoffMet{File: file.ID, Title: file.Title, Origin: origin})
}

// deliver publishes an event of another context, and waits for the work that it causes.
func (f *fixture) deliver(m domain.Message) {
	f.t.Helper()
	f.app.Deliver(f.t, m)
	f.lifetime.Wait()
}

func (f *fixture) onlyJob(file sourceFile) jobRow {
	f.t.Helper()
	var rows []jobRow
	if err := f.db.Conn(context.Background()).Where("media_file_id = ?", file.ID).Find(&rows).Error; err != nil {
		f.t.Fatal(err)
	}
	if len(rows) != 1 {
		f.t.Fatalf("file %s has %d jobs, want 1", file.ID, len(rows))
	}
	return rows[0]
}

func (f *fixture) job(id domain.JobID) jobRow {
	f.t.Helper()
	row, err := jobIn(f.db.Conn(context.Background()), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return row
}

// eventually waits for the job to satisfy ok, since the socket handles frames on its own goroutine.
func (f *fixture) eventually(id domain.JobID, what string, ok func(jobRow) bool) jobRow {
	f.t.Helper()
	deadline := time.Now().Add(eventuallyWithin)
	for {
		row := f.job(id)
		if ok(row) {
			return row
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("job %s never got %s: %+v", id, what, row)
		}
		time.Sleep(eventuallyEvery)
	}
}

func (f *fixture) inState(id domain.JobID, state api.JobState) jobRow {
	f.t.Helper()
	return f.eventually(id, string(state), func(r jobRow) bool { return r.State == state })
}

func (f *fixture) schedule() {
	f.t.Helper()
	if err := f.jobs.Schedule(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	f.lifetime.Wait()
}

// capableHello is an agent with one NVIDIA device that passed HEVC 10-bit encode.
func capableHello(hostname string) agentproto.Hello {
	hello := testHello(domain.NewID[domain.AgentID]())
	hello.Hostname = hostname
	return hello
}

// offered schedules and returns the offer the agent receives.
func (f *fixture) offered(a *testAgent) agentproto.JobOffer {
	f.t.Helper()
	f.schedule()
	return decodeBody[agentproto.JobOffer](f.t, a.expect(agentproto.TypeJobOffer))
}

// lease offers the next job to the agent and accepts it.
func (f *fixture) lease(a *testAgent) agentproto.JobSpec {
	f.t.Helper()
	offer := f.offered(a)
	a.send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: offer.Spec.Job})
	f.inState(offer.Spec.Job, api.StateLeased)
	return offer.Spec
}

// beat sends a heartbeat listing one job and waits until the server recorded its stage.
func (f *fixture) beat(a *testAgent, job domain.JobID, stage agentproto.Stage, progress float64) {
	f.t.Helper()
	a.send(agentproto.TypeHeartbeat, agentproto.Heartbeat{ScratchFree: testScratchFree, Jobs: []agentproto.JobHeartbeat{{Job: job, Stage: stage, Progress: progress}}})
	f.eventually(job, string(stage), func(r jobRow) bool { return r.State == stageStates[stage] && r.Progress == progress })
}

// request sends an agent HTTP request to the fixture's server, and closes the response after the test.
func (f *fixture) request(agent domain.AgentID, method, path string, header http.Header, body []byte) *http.Response {
	f.t.Helper()
	resp := f.open(agent, method, path, header, body)
	f.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func (f *fixture) open(agent domain.AgentID, method, path string, header http.Header, body []byte) *http.Response {
	f.t.Helper()
	req, err := http.NewRequest(method, f.app.URL()+path, bytes.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	maps.Copy(req.Header, header)
	req.Header.Set(agentproto.HeaderAuthorization, agentproto.BearerPrefix+apptest.AgentSecret)
	req.Header.Set(agentproto.HeaderAgentID, string(agent))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// put uploads a chunk of the output at offset; complete marks the last chunk with the digest of whole.
func (f *fixture) put(agent domain.AgentID, job domain.JobID, offset int64, chunk, whole []byte, complete bool) *http.Response {
	f.t.Helper()
	header := http.Header{}
	header.Set(agentproto.HeaderUploadOffset, strconv.FormatInt(offset, 10))
	header.Set(agentproto.HeaderUploadLength, strconv.Itoa(len(whole)))
	if complete {
		sum := sha256.Sum256(whole)
		header.Set(agentproto.HeaderUploadComplete, agentproto.UploadCompleteTrue)
		header.Set(agentproto.HeaderContentDigest, agentproto.DigestSHA256Prefix+base64.StdEncoding.EncodeToString(sum[:])+agentproto.DigestSuffix)
	}
	return f.request(agent, http.MethodPut, agentproto.OutputPath(job), header, chunk)
}

// passingReport is what an agent reports for an output that passed every check.
func passingReport(output []byte) agentproto.VerifyReport {
	sum := sha256.Sum256(output)
	return agentproto.VerifyReport{
		DecodeOK: true, StreamMapOK: true, CopiedStreamsOK: true, OutputSize: int64(len(output)),
		SHA256: fmt.Sprintf("%x", sum),
	}
}

// hevcOutput is how ffprobe reads a good output of the movie.
func hevcOutput() libraryapi.MediaInfo {
	info := h264Movie(0)
	info.Streams[0] = libraryapi.Stream{Index: 0, Kind: libraryapi.StreamVideo, Codec: api.VideoCodecHEVC, BitDepth: tenBit}
	return info
}

// uploadAndReport puts the whole output, then reports the result, and waits for the server's checks.
func (f *fixture) uploadAndReport(a *testAgent, spec agentproto.JobSpec, output []byte) {
	f.t.Helper()
	f.beat(a, spec.Job, agentproto.StageUploading, 0)
	f.prober.setMissing(f.job(spec.Job).StagingPath, hevcOutput())
	if resp := f.put(a.id, spec.Job, 0, output, output, true); resp.StatusCode != http.StatusNoContent {
		f.t.Fatalf("upload = %d: %s", resp.StatusCode, readAll(f.t, resp))
	}
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeUploaded, Verify: passingReport(output)})
	f.eventually(spec.Job, "the result", func(r jobRow) bool { return r.State != api.StateUploading })
	f.settle()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
