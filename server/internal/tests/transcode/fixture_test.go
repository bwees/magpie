package transcode_test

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
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/apptest"
	"magpie/internal/clients/disk"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
	"github.com/coder/websocket"
)

func (f *fixture) dial(id domain.AgentID, secret string) (*websocket.Conn, *http.Response, error) {
	return dialAgent(f.app.URL()+agentproto.ControlPath, id, secret)
}

// eventuallyAgent waits for the agent to satisfy ok, since the socket handles frames on its own goroutine.
func (f *fixture) eventuallyAgent(id domain.AgentID, what string, ok func(domain.Agent) bool) {
	f.t.Helper()
	deadline := time.Now().Add(eventuallyWithin)
	for !ok(f.agent(id)) {
		if time.Now().After(deadline) {
			f.t.Fatalf("agent %s never got %s: %+v", id, what, f.agent(id))
		}
		time.Sleep(eventuallyEvery)
	}
}

func (f *fixture) agentRows() int64 {
	f.t.Helper()
	var n int64
	if err := f.db.Conn(context.Background()).Table(models.AgentsTable).Count(&n).Error; err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) agent(id domain.AgentID) domain.Agent {
	f.t.Helper()
	agents, err := f.service.Agents(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	for _, a := range agents {
		if a.ID == id {
			return a
		}
	}
	f.t.Fatalf("agent %s not found", id)
	return domain.Agent{}
}

// connect dials, sends hello and returns the agent with the server's Welcome.
func (f *fixture) connect(hello agentproto.Hello) (*testAgent, agentproto.Welcome) {
	f.t.Helper()
	conn, _, err := f.dial(hello.AgentID, apptest.AgentSecret)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = conn.CloseNow() })
	a := &testAgent{t: f.t, id: hello.AgentID, conn: conn}
	a.send(agentproto.TypeHello, hello)
	welcome := decodeBody[agentproto.Welcome](f.t, a.expect(agentproto.TypeWelcome))
	return a, welcome
}

func (f *fixture) do(user domain.Principal, method, path string, in any) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.app.As(user).Do(method, "/api"+path, in)
}

// touchUnseen moves the jobs not yet listed to the newest update time, as progress or a retry does.
func (f *fixture) touchUnseen(seen []string) {
	f.t.Helper()
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		q := f.db.Conn(ctx).Model(&models.JobRow{})
		if len(seen) > 0 {
			q = q.Where("id NOT IN ?", seen)
		}
		return q.Update("updated_at", f.app.Now().Add(time.Hour)).Error
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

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
	db        *database.DB
	store     *settings.Store
	service   *services.AgentService
	jobs      *services.TranscodeService
	hub       *providers.AgentHub
	transfers *controllers.TransferController
	gate      *providers.TransferGate
	lifetime  *providers.Lifetime
	library   *seeds.Library
	catalog   *seeds.Catalog
	prober    *testProber
	events    *recorder
	root      string
}

// newFixture has no Loop, so that a test decides when the scheduler runs.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	return startFixture(t, apptest.New, controllers.NewTranscodeController)
}

// startFixture starts Transcode without its admin routes. extra has more constructors.
func startFixture(t *testing.T, start func(testing.TB, ...any) *apptest.App, extra ...any) *fixture {
	t.Helper()
	f := &fixture{t: t, prober: &testProber{infos: map[string]domain.MediaInfo{}, videoEnds: map[string]time.Duration{}}, events: &recorder{}, root: t.TempDir()}
	f.app = start(t, append([]any{
		providers.NewAgentHub, providers.NewTransferGate, providers.NewLifetime, providers.NewWake, apptest.Value(services.DefaultTimings),
		services.NewAgentService, services.NewTranscodeService, controllers.NewAgentSocketController, controllers.NewTransferController,
		disk.NewFileStat, apptest.Value(f.prober), apptest.Value(f.events), apptest.Value(fakes.NewTMDB()),
	}, extra...)...)
	f.db, f.store, f.lifetime = f.app.DB(), f.app.Get[*settings.Store](), f.app.Get[*providers.Lifetime]()
	f.library, f.catalog = seeds.NewLibrary(t, f.db), seeds.NewCatalog(t, f.db)
	f.service, f.jobs, f.transfers = f.app.Get[*services.AgentService](), f.app.Get[*services.TranscodeService](), f.app.Get[*controllers.TransferController]()
	f.hub, f.gate = f.app.Get[*providers.AgentHub](), f.app.Get[*providers.TransferGate]()
	f.knownEncoder(domain.CapEncHEVC10)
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

type testProber struct {
	mu    sync.Mutex
	infos map[string]domain.MediaInfo
	// videoEnds holds the files whose video ends before the file does.
	videoEnds map[string]time.Duration
}

func (p *testProber) set(path string, info domain.MediaInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.infos[path] = info
}

// setMissing is set for a path without media info.
func (p *testProber) setMissing(path string, info domain.MediaInfo) {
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

func (p *testProber) Probe(_ context.Context, path string) (domain.MediaInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	info, ok := p.infos[path]
	if !ok {
		return domain.MediaInfo{}, fmt.Errorf("probe %s: %w", path, fs.ErrNotExist)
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
func (f *fixture) knownEncoder(c domain.Capability) {
	f.t.Helper()
	row := models.PassedCapabilityRow{Capability: c, AgentID: domain.NewID[domain.AgentID](), PassedAt: testStart}
	if err := f.db.Write(context.Background(), func(ctx context.Context) error { return f.db.Conn(ctx).Create(&row).Error }); err != nil {
		f.t.Fatal(err)
	}
}

// setPolicy changes the stored policy, as Settings → Transcode would.
func (f *fixture) setPolicy(change func(*domain.TranscodePolicy)) {
	f.t.Helper()
	policy, err := repositories.PolicyKey.Get(context.Background(), f.store)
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
	domain.MediaFile
	content []byte
}

func h264Movie(size int64) domain.MediaInfo {
	return domain.MediaInfo{
		Container:   "matroska,webm",
		Duration:    domain.Duration(movieLength),
		BitrateKbps: movieMbps * domain.KbpsPerMbps,
		Width:       movieWidth,
		Height:      movieHeight,
		HDR:         domain.HDRNone,
		Streams: []domain.Stream{
			{Index: 0, Kind: domain.StreamVideo, Codec: "h264", BitDepth: 8},
			{Index: 1, Kind: domain.StreamAudio, Codec: "eac3", Language: "en"},
			{Index: 2, Kind: domain.StreamAudio, Codec: "aac", Language: "ja"},
			{Index: 3, Kind: domain.StreamSubtitle, Codec: "subrip", Language: "en"},
		},
	}
}

// addFile writes a movie to disk and puts it in the library.
func (f *fixture) addFile(info domain.MediaInfo) sourceFile {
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
	title := domain.Title{ID: domain.NewID[domain.TitleID](), External: domain.ExternalIDs{Tmdb: domain.TmdbID(rand.Int32())}, Kind: domain.MediaKindMovie, Name: "Movie", Year: 2021}
	f.catalog.PutTitle(title)
	file := domain.MediaFile{
		ID: id, Title: title.ID, Episodes: []domain.EpisodeRef{}, RootFolder: f.root, Path: path,
		Size: int64(len(content)), MediaInfo: info, Origin: domain.OriginDownload, ImportedAt: testStart,
	}
	f.library.Put(file, "library-"+string(id))
	f.prober.set(path, info)
	return sourceFile{MediaFile: file, content: content}
}

// replaceSource writes new bytes over the file, as an upgrade or a tag edit would.
func (f *fixture) replaceSource(file sourceFile) {
	f.t.Helper()
	if err := os.WriteFile(file.Path, append(file.content, []byte("changed\n")...), 0o644); err != nil {
		f.t.Fatal(err)
	}
	f.library.Put(file.MediaFile, "library-changed-"+string(file.ID))
}

func (f *fixture) cutoff(file sourceFile, origin domain.Origin) {
	f.t.Helper()
	f.deliver(events.CutoffMet{File: file.ID, Title: file.Title, Origin: origin})
}

// deliver publishes an event of another context, and waits for the work that it causes.
func (f *fixture) deliver(m domain.Message) {
	f.t.Helper()
	f.app.Deliver(f.t, m)
	f.lifetime.Wait()
}

func (f *fixture) onlyJob(file sourceFile) models.JobRow {
	f.t.Helper()
	var rows []models.JobRow
	if err := f.db.Conn(context.Background()).Where("media_file_id = ?", file.ID).Find(&rows).Error; err != nil {
		f.t.Fatal(err)
	}
	if len(rows) != 1 {
		f.t.Fatalf("file %s has %d jobs, want 1", file.ID, len(rows))
	}
	return rows[0]
}

func (f *fixture) job(id domain.JobID) models.JobRow {
	f.t.Helper()
	row, err := repositories.JobIn(f.db.Conn(context.Background()), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return row
}

// eventually waits for the job to satisfy ok, since the socket handles frames on its own goroutine.
func (f *fixture) eventually(id domain.JobID, what string, ok func(models.JobRow) bool) models.JobRow {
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

func (f *fixture) inState(id domain.JobID, state domain.JobState) models.JobRow {
	f.t.Helper()
	return f.eventually(id, string(state), func(r models.JobRow) bool { return r.State == state })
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
	f.inState(offer.Spec.Job, domain.JobStateLeased)
	return offer.Spec
}

// beat sends a heartbeat listing one job and waits until the server recorded its stage.
func (f *fixture) beat(a *testAgent, job domain.JobID, stage agentproto.Stage, progress float64) {
	f.t.Helper()
	a.send(agentproto.TypeHeartbeat, agentproto.Heartbeat{ScratchFree: testScratchFree, Jobs: []agentproto.JobHeartbeat{{Job: job, Stage: stage, Progress: progress}}})
	f.eventually(job, string(stage), func(r models.JobRow) bool { return r.State == services.StageStates[stage] && r.Progress == progress })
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
func hevcOutput() domain.MediaInfo {
	info := h264Movie(0)
	info.Streams[0] = domain.Stream{Index: 0, Kind: domain.StreamVideo, Codec: domain.VideoCodecHEVC, BitDepth: domain.TenBit}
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
	f.eventually(spec.Job, "the result", func(r models.JobRow) bool { return r.State != domain.JobStateUploading })
	f.settle()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func (f *fixture) setPrefetch(id domain.JobID, prefetch bool) {
	f.t.Helper()
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		return f.db.Conn(ctx).Model(&models.JobRow{}).Where("id = ?", id).Update("prefetch", prefetch).Error
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// progress waits for the nth JobProgressed, which the server publishes after the commit.
func (f *fixture) progress(n int) events.JobProgressed {
	f.t.Helper()
	deadline := time.Now().Add(eventuallyWithin)
	for {
		if events := f.published[events.JobProgressed](); len(events) >= n {
			return events[n-1]
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("no JobProgressed number %d", n)
		}
		time.Sleep(eventuallyEvery)
	}
}

func (f *fixture) offeredToAny(agents []*testAgent) agentproto.JobOffer {
	f.t.Helper()
	f.schedule()
	row := f.firstOffered()
	if row == nil {
		f.t.Fatal("no agent was offered a job")
	}
	for _, a := range agents {
		if *row.AgentID == a.id {
			return decodeBody[agentproto.JobOffer](f.t, a.expect(agentproto.TypeJobOffer))
		}
	}
	f.t.Fatal("the offer went to an unknown agent")
	return agentproto.JobOffer{}
}

func (f *fixture) firstOffered() *models.JobRow {
	var rows []models.JobRow
	if err := f.db.Conn(context.Background()).Where("state = ?", domain.JobStateOffered).Find(&rows).Error; err != nil {
		f.t.Fatal(err)
	}
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func (f *fixture) agentNamed(agents []*testAgent, offer agentproto.JobOffer) *testAgent {
	row := f.job(offer.Spec.Job)
	for _, a := range agents {
		if a.id == *row.AgentID {
			return a
		}
	}
	f.t.Fatal("offer went to an unknown agent")
	return nil
}

// verified runs a job through to VERIFIED.
func (f *fixture) verified() (sourceFile, agentproto.JobSpec, *testAgent) {
	f.t.Helper()
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.uploadAndReport(a, spec, []byte("hevc output"))
	f.inState(spec.Job, domain.JobStateVerified)
	return file, spec, a
}

// leaseLargeSource leases one agent the job of a source far larger than the socket buffers.
func (f *fixture) leaseLargeSource() (*testAgent, agentproto.JobSpec) {
	f.t.Helper()
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	if err := os.Truncate(file.Path, stalledSourceSize); err != nil {
		f.t.Fatal(err)
	}
	return a, spec
}

// stalledPut starts an upload whose body the agent stops sending partway.
func (f *fixture) stalledPut(agent domain.AgentID, job domain.JobID, body io.Reader) {
	if resp, err := f.putStream(agent, job, body, stalledOutputSize); err == nil {
		_ = resp.Body.Close()
	}
}

// putStream uploads body as the first chunk of an output of length bytes.
func (f *fixture) putStream(agent domain.AgentID, job domain.JobID, body io.Reader, length int) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPut, f.app.URL()+agentproto.OutputPath(job), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(agentproto.HeaderAuthorization, agentproto.BearerPrefix+apptest.AgentSecret)
	req.Header.Set(agentproto.HeaderAgentID, string(agent))
	req.Header.Set(agentproto.HeaderUploadOffset, "0")
	req.Header.Set(agentproto.HeaderUploadLength, strconv.Itoa(length))
	return http.DefaultClient.Do(req)
}

// stalledIn waits until a goroutine is blocked on the network inside fn, so the test can stop the
// server while a transfer is stuck there.
func (f *fixture) stalledIn(fn string) {
	f.t.Helper()
	deadline := time.Now().Add(eventuallyWithin)
	for !blockedOnNetwork(f.t, fn) {
		if time.Now().After(deadline) {
			f.t.Fatalf("no goroutine is blocked on the network in %s", fn)
		}
		time.Sleep(eventuallyEvery)
	}
}

// transferEnds waits for the handler of the only transfer to give back its slot.
func (f *fixture) transferEnds() {
	f.t.Helper()
	next := holder(providers.DirectionSource)
	deadline := time.Now().Add(eventuallyWithin)
	for !f.gate.Acquire(next, providers.RankUpload, 1) {
		if time.Now().After(deadline) {
			f.t.Fatalf("the transfer still runs after %v", eventuallyWithin)
		}
		time.Sleep(eventuallyEvery)
	}
}

func (f *fixture) jobsOf(file sourceFile) []models.JobRow {
	f.t.Helper()
	var rows []models.JobRow
	if err := f.db.Conn(context.Background()).Where("media_file_id = ?", file.ID).Order("queued_at, id").Find(&rows).Error; err != nil {
		f.t.Fatal(err)
	}
	return rows
}

func (f *fixture) skips(reason domain.SkipReason) []events.TranscodeSkipped {
	f.t.Helper()
	all := f.published[events.TranscodeSkipped]()
	return slices.DeleteFunc(all, func(e events.TranscodeSkipped) bool { return e.Reason != reason })
}

// stagedJob stores a job in state whose staged file sits in dir, and writes that file unless absent.
func (f *fixture) stagedJob(dir string, kind domain.JobKind, state domain.JobState, onDisk bool) string {
	f.t.Helper()
	id := domain.NewID[domain.JobID]()
	path := services.StagedPath(dir, id, kind)
	row := models.JobRow{
		ID: id, Kind: kind, MediaFileID: domain.NewID[domain.MediaFileID](), TitleID: domain.NewID[domain.TitleID](),
		Origin: domain.OriginDownload, State: state, Attempt: 1, ExcludedAgents: "[]", StagingPath: path,
		QueuedAt: testStart, UpdatedAt: testStart,
	}
	if err := f.db.Write(context.Background(), func(ctx context.Context) error { return f.db.Conn(ctx).Create(&row).Error }); err != nil {
		f.t.Fatal(err)
	}
	if onDisk {
		f.writeStaged(path)
	}
	return path
}

func (f *fixture) writeStaged(path string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, stagedBytes, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) runAgentJob(file sourceFile, language domain.Language) {
	f.t.Helper()
	f.deliver(events.RunAgentJob{Kind: domain.JobKindWhisper, MediaFile: file.ID, Language: language, Model: domain.WhisperModelLargeV3Turbo})
}
