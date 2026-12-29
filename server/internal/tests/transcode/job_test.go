package transcode_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/apptest"
	"magpie/internal/controllers"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/services"
	"magpie/internal/workflows"

	"github.com/skudra-go/ant"
)

// Seed 1.
func TestCutoffQueuesATranscodeCappedAtTheResolutionsRate(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))

	f.cutoff(file, domain.OriginDownload)

	job := f.onlyJob(file)
	if job.State != domain.JobStateQueued || job.MaxRateKbps != domain.DefaultCap1080Mbps*domain.KbpsPerMbps || job.Attempt != 1 {
		t.Fatalf("job = %+v, want QUEUED with MaxRateKbps %d", job, domain.DefaultCap1080Mbps*domain.KbpsPerMbps)
	}
	a, _ := f.connect(capableHello("gpu-a"))
	offer := f.offered(a)
	if offer.Spec.Transcode.MaxRateKbps != 10000 || offer.Spec.Transcode.BufSizeKbps != 20000 ||
		offer.Spec.Transcode.Encoder != services.EncoderHEVCNVENC || offer.Spec.Source.ETag == "" {
		t.Fatalf("offer = %+v", offer.Spec.Transcode)
	}
}

func TestTheLoopOffersAJobAsSoonAsItIsQueued(t *testing.T) {
	f := startFixture(t, apptest.New, controllers.NewTranscodeController, workflows.NewTranscodeLoop)
	a, _ := f.connect(capableHello("gpu-a"))
	file := f.addFile(h264Movie(0))

	f.cutoff(file, domain.OriginDownload)

	if offer := decodeBody[agentproto.JobOffer](t, a.expect(agentproto.TypeJobOffer)); offer.Spec.Job != f.onlyJob(file).ID {
		t.Fatalf("offer = %+v, want the job of the file", offer.Spec)
	}
}

// Seed 2.
func TestCutoffSkipsAFileAlreadyInTheTargetCodecUnderItsCap(t *testing.T) {
	f := newFixture(t)
	info := hevcOutput()
	info.BitrateKbps = 8 * domain.KbpsPerMbps
	file := f.addFile(info)

	f.cutoff(file, domain.OriginDownload)

	skipped := f.published[events.TranscodeSkipped]()
	if len(skipped) != 1 || skipped[0].Reason != domain.SkipAlreadyTarget {
		t.Fatalf("skips = %+v, want ALREADY_TARGET", skipped)
	}
	f.cutoff(file, domain.OriginDownload)
	if n := len(f.published[events.TranscodeSkipped]()); n != 1 {
		t.Fatalf("skipped %d times, want once under one policy", n)
	}
}

// Seed 7.
func TestARepeatedCutoffMetQueuesOneJob(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))

	f.cutoff(file, domain.OriginDownload)
	f.cutoff(file, domain.OriginDownload)

	f.onlyJob(file)
	if n := len(f.published[events.JobQueued]()); n != 1 {
		t.Fatalf("JobQueued published %d times, want once", n)
	}
}

// Seed 29.
func TestLifecycleEventsAcrossALeaseExpiry(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginLibraryScan)
	a, _ := f.connect(capableHello("gpu-a"))

	spec := f.lease(a)
	f.app.Advance(services.DefaultTimings.LeaseTTL + time.Second)
	f.schedule()
	f.inState(spec.Job, domain.JobStateQueued)
	_ = a.conn.CloseNow()
	b, _ := f.connect(capableHello("gpu-b"))
	f.lease(b)

	queued := f.published[events.JobQueued]()
	if len(queued) != 1 || queued[0].Origin != domain.OriginLibraryScan || queued[0].Title != file.Title {
		t.Fatalf("JobQueued = %+v, want one with origin LIBRARY_SCAN", queued)
	}
	started := f.published[events.JobStarted]()
	want := []events.JobStarted{
		{Job: spec.Job, Kind: domain.JobKindTranscode, MediaFile: file.ID, Agent: a.id, Attempt: 1},
		{Job: spec.Job, Kind: domain.JobKindTranscode, MediaFile: file.ID, Agent: b.id, Attempt: 2},
	}
	if !slices.Equal(started, want) {
		t.Fatalf("JobStarted = %+v, want %+v", started, want)
	}
}

// Seed 11.
func TestLeaseExpiryRequeuesAwayFromTheAgentForTwoMinutes(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.beat(a, spec.Job, agentproto.StageEncoding, 0.5)

	f.app.Advance(services.DefaultTimings.LeaseTTL + time.Second)
	f.schedule()

	job := f.inState(spec.Job, domain.JobStateQueued)
	if job.Attempt != 2 || job.AgentID != nil {
		t.Fatalf("job = %+v, want attempt 2 and no agent", job)
	}
	failed := f.published[events.JobFailed]()
	if len(failed) != 1 || failed[0].Final {
		t.Fatalf("JobFailed = %+v, want one that isn't final", failed)
	}
	f.app.Advance(services.DefaultTimings.AvoidAgent - 2*time.Second)
	f.schedule()
	if job := f.job(spec.Job); job.State != domain.JobStateQueued {
		t.Fatalf("job = %s, want it kept from agent A for 2 minutes", job.State)
	}
	f.app.Advance(2 * time.Second)
	if offer := f.offered(a); offer.Spec.Job != spec.Job {
		t.Fatalf("offer = %s, want %s once the 2 minutes passed", offer.Spec.Job, spec.Job)
	}
}

func TestProgressSaysWhetherTheJobStillWaitsAsAPrefetch(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.setPrefetch(spec.Job, true)
	f.beat(a, spec.Job, agentproto.StageFetching, 0.5)
	if p := f.progress(1); !p.Prefetched {
		t.Errorf("progress = %+v, want prefetched while it waits for a slot", p)
	}

	f.setPrefetch(spec.Job, false)
	f.beat(a, spec.Job, agentproto.StageEncoding, 0.1)
	if p := f.progress(2); p.Prefetched {
		t.Errorf("progress = %+v, want not prefetched once started", p)
	}
}

// Seed 12.
func TestHeartbeatsKeepAnUploadsLeaseAlive(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)

	for beat := range 2 * services.DefaultTimings.LeaseTTL / services.DefaultTimings.HeartbeatEvery {
		f.app.Advance(services.DefaultTimings.HeartbeatEvery)
		f.beat(a, spec.Job, agentproto.StageUploading, float64(beat)/100)
		f.schedule()
	}

	if job := f.job(spec.Job); job.State != domain.JobStateUploading || job.Attempt != 1 {
		t.Fatalf("job = %s attempt %d, want still UPLOADING on attempt 1", job.State, job.Attempt)
	}
}

func TestAnAgentCheckingItsOutputKeepsTheJob(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.beat(a, spec.Job, agentproto.StageEncoding, 1)

	for beat := range 2 * services.DefaultTimings.LeaseTTL / services.DefaultTimings.HeartbeatEvery {
		f.app.Advance(services.DefaultTimings.HeartbeatEvery)
		f.beat(a, spec.Job, agentproto.StageChecking, float64(beat)/100)
		f.schedule()
	}

	if job := f.job(spec.Job); job.State != domain.JobStateChecking || job.Attempt != 1 {
		t.Fatalf("job = %s attempt %d, want still CHECKING on attempt 1", job.State, job.Attempt)
	}
	f.uploadAndReport(a, spec, []byte("hevc output"))
}

// Seed 13: a restarted agent back with the job's scratch gets it back at once, and the server resumes the
// download at the agent's offset. Only a crash counts as an attempt.
func TestRestartedAgentResumesItsJob(t *testing.T) {
	t.Run("told to stop on the last attempt", func(t *testing.T) { restartedAgentResumes(t, true, services.MaxAttempts, services.MaxAttempts) })
	t.Run("crashed", func(t *testing.T) { restartedAgentResumes(t, false, 1, 2) })
}

func restartedAgentResumes(t *testing.T, interrupted bool, attempt, resumedAs int) {
	t.Helper()
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	hello := capableHello("gpu-a")
	a, _ := f.connect(hello)
	spec := f.lease(a)
	const have = 100
	f.beat(a, spec.Job, agentproto.StageFetching, float64(have)/float64(len(file.content)))

	f.updateJobs(ant.Eq(&models.Jobs.ID, spec.Job), ant.Set(&models.Jobs.Attempt, attempt))
	_ = a.conn.CloseNow()
	hello.ResumableJobs = []agentproto.ResumableJob{{Job: spec.Job, SourceETag: spec.Source.ETag, BytesHave: have, Interrupted: interrupted}}
	a, _ = f.connect(hello)
	f.inState(spec.Job, domain.JobStateQueued)
	offer := f.offered(a)
	if offer.Spec.Job != spec.Job || offer.Spec.Source.ETag != spec.Source.ETag {
		t.Fatalf("offer = %+v, want job %s back with the same ETag", offer.Spec, spec.Job)
	}
	a.send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: spec.Job})
	if job := f.inState(spec.Job, domain.JobStateLeased); job.Attempt != resumedAs {
		t.Fatalf("attempt = %d, want %d", job.Attempt, resumedAs)
	}

	header := http.Header{}
	header.Set("Range", "bytes="+strconv.Itoa(have)+"-")
	header.Set("If-Range", spec.Source.ETag)
	resp := f.request(a.id, http.MethodGet, spec.Source.URL, header, nil)
	if body := readAll(t, resp); resp.StatusCode != http.StatusPartialContent || string(body) != string(file.content[have:]) {
		t.Fatalf("resumed download = %d, %d bytes; want 206 with the rest", resp.StatusCode, len(body))
	}

	b, _ := f.connect(capableHello("gpu-b"))
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeFailed, Error: "exit status 1"})
	if attempt == services.MaxAttempts {
		f.inState(spec.Job, domain.JobStateFailed)
		return
	}
	f.inState(spec.Job, domain.JobStateQueued)
	f.app.Advance(services.RetryBackoff[len(services.RetryBackoff)-1])
	f.schedule()
	if job := f.job(spec.Job); job.AgentID == nil || *job.AgentID != b.id {
		t.Fatalf("job = %s on %v, want the next attempt on agent B", job.State, job.AgentID)
	}
}

// Seed 14, the server's part.
func TestSourceChangedMidDownloadServesTheWholeNewFile(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.replaceSource(file)

	header := http.Header{}
	header.Set("Range", "bytes=10-")
	header.Set("If-Range", spec.Source.ETag)
	resp := f.request(a.id, http.MethodGet, spec.Source.URL, header, nil)

	body := readAll(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == spec.Source.ETag || len(body) <= len(file.content) {
		t.Fatalf("download = %d with ETag %s and %d bytes; want 200 with the new file", resp.StatusCode, resp.Header.Get("ETag"), len(body))
	}
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeFailed, Error: agentproto.ErrorSourceChanged})
	if job := f.inState(spec.Job, domain.JobStateFailed); job.Error != services.ReasonSourceChanged {
		t.Fatalf("job error = %q, want %s and no retry", job.Error, services.ReasonSourceChanged)
	}
}

// Seed 15.
func TestSourceChangedBeforeTheSwapFailsVerification(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	f.replaceSource(file)

	f.uploadAndReport(a, spec, []byte("hevc output"))

	if job := f.job(spec.Job); job.State != domain.JobStateFailed || job.Error != services.ReasonSourceChanged {
		t.Fatalf("job = %s %q, want FAILED SOURCE_CHANGED", job.State, job.Error)
	}
	if n := len(f.published[events.TranscodeVerified]()); n != 0 {
		t.Fatalf("TranscodeVerified published %d times, want none", n)
	}
}

// The happy path through the server: upload, the server's checks, then TranscodeVerified for Library.
func TestVerifiedUploadPublishesTranscodeVerified(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	output := []byte("hevc output")
	f.uploadAndReport(a, spec, output)
	staged := f.job(spec.Job).StagingPath

	verified := f.published[events.TranscodeVerified]()
	if len(verified) != 1 {
		t.Fatalf("TranscodeVerified = %+v, want one", verified)
	}
	got := verified[0]
	if got.StagedPath != staged || got.SourceETag != "library-"+string(file.ID) || got.Stats.NewSize != int64(len(output)) ||
		got.Stats.OldSize != file.Size || got.Stats.VideoCodec != domain.VideoCodecHEVC || got.Stats.Agent != a.id {
		t.Fatalf("TranscodeVerified = %+v", got)
	}
	if staged != services.StagedPath(f.root+"/.magpie-staging", spec.Job, domain.JobKindTranscode) {
		t.Fatalf("staged at %s, want the library's staging dir", staged)
	}
	if job := f.job(spec.Job); job.State != domain.JobStateVerified {
		t.Fatalf("job = %s, want VERIFIED", job.State)
	}
}

// Seed 16.
func TestDigestMismatchEmptiesTheStagedFile(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	output := []byte("hevc output")

	resp := f.put(a.id, spec.Job, 0, []byte("hevc outpuX"), output, true)

	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PUT = %d, want 422", resp.StatusCode)
	}
	head := f.request(a.id, http.MethodHead, spec.OutputURL, nil, nil)
	if head.Header.Get(agentproto.HeaderUploadOffset) != "0" {
		t.Fatalf("offset after a digest mismatch = %s, want 0", head.Header.Get(agentproto.HeaderUploadOffset))
	}
	if resp := f.put(a.id, spec.Job, 0, output, output, true); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("re-upload = %d, want 204", resp.StatusCode)
	}
}

// Seed 17.
func TestOffsetMismatchAnswersTheCommittedOffset(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	const committed, ahead = 4 << 20, 8 << 20
	output := make([]byte, 2*ahead)

	if resp := f.put(a.id, spec.Job, 0, output[:committed], output, false); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("first chunk = %d", resp.StatusCode)
	}
	resp := f.put(a.id, spec.Job, ahead, output[ahead:], output, true)

	if resp.StatusCode != http.StatusConflict || resp.Header.Get(agentproto.HeaderUploadOffset) != "4194304" {
		t.Fatalf("PUT at 8 MiB = %d with Upload-Offset %s, want 409 with 4194304", resp.StatusCode, resp.Header.Get(agentproto.HeaderUploadOffset))
	}
}

// An agent answers a 422 with a new upload from offset 0, which does not help here.
func TestABodyPastTheUploadLengthIsABadRequest(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)

	if resp := f.put(a.id, spec.Job, 0, []byte("hevc output"), []byte("hevc"), false); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT = %d, want 400", resp.StatusCode)
	}
}

// Seed 18: a second agent with the same bad output points at the file, so it keeps its original.
func TestAFileWhoseOutputsFailTheirChecksKeepsItsOriginal(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	b, _ := f.connect(capableHello("gpu-b"))
	agents := []*testAgent{a, b}
	report := passingReport([]byte("output"))
	report.FrameDelta = -agentproto.MaxMissingFrames - 1

	lost := f.offeredToAny(agents)
	f.agentNamed(agents, lost).send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: lost.Spec.Job})
	f.inState(lost.Spec.Job, domain.JobStateLeased)
	f.app.Advance(services.DefaultTimings.LeaseTTL + time.Second)
	f.schedule()

	var job domain.JobID
	for range services.BadOutputAttempts {
		offer := f.offeredToAny(agents)
		job = offer.Spec.Job
		holder := f.agentNamed(agents, offer)
		holder.send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: job})
		f.inState(job, domain.JobStateLeased)
		holder.send(agentproto.TypeJobResult, agentproto.JobResult{Job: job, Outcome: agentproto.OutcomeFailed, Error: agentproto.ErrorVerifyFailed, Verify: report})
		f.eventually(job, "the attempt to end", func(r models.JobRow) bool { return r.AgentID == nil })
		f.app.Advance(services.RetryBackoff[len(services.RetryBackoff)-1])
	}

	if skips := f.skips(domain.SkipFailedChecks); len(skips) != 1 || skips[0].MediaFile != file.ID {
		t.Fatalf("skips = %+v, want the file's original kept", skips)
	}
	if failed := f.published[events.JobFailed](); len(failed) != 2 || failed[1].Final {
		t.Fatalf("JobFailed = %+v, want the lost lease and the first bad output, neither final", failed)
	}
	if exists(f.job(job).StagingPath) || len(f.published[events.TranscodeVerified]()) != 0 {
		t.Fatal("an output was staged or verified")
	}
	f.cutoff(file, domain.OriginDownload)
	if jobs := f.jobsOf(file); len(jobs) != 1 {
		t.Fatalf("jobs = %d, want no new one under the same policy", len(jobs))
	}
}

// Seed 20, the HTTP part: the third transfer over the cap is told to come back.
func TestTransferCapRefusesASourceDownloadWhileFull(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	for _, job := range []domain.JobID{domain.NewID[domain.JobID](), domain.NewID[domain.JobID]()} {
		if !f.gate.Acquire(providers.TransferHolder{Job: job, Direction: providers.DirectionOutput}, providers.RankUpload, services.DefaultTransferCap) {
			t.Fatal("upload refused under the cap")
		}
	}

	resp := f.request(a.id, http.MethodGet, spec.Source.URL, nil, nil)

	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get(agentproto.HeaderRetryAfter) != "5" {
		t.Fatalf("download = %d Retry-After %q, want 503 and 5", resp.StatusCode, resp.Header.Get(agentproto.HeaderRetryAfter))
	}
}

// Seed 22.
func TestThreeFailedAttemptsFailTheJobUntilARetry(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	agents := []*testAgent{}
	for _, name := range []string{"gpu-a", "gpu-b", "gpu-c"} {
		a, _ := f.connect(capableHello(name))
		agents = append(agents, a)
	}

	var job domain.JobID
	for attempt := 1; attempt <= services.MaxAttempts; attempt++ {
		offer := f.offeredToAny(agents)
		job = offer.Spec.Job
		holder := f.agentNamed(agents, offer)
		holder.send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: job})
		f.inState(job, domain.JobStateLeased)
		holder.send(agentproto.TypeJobResult, agentproto.JobResult{Job: job, Outcome: agentproto.OutcomeFailed, Error: "encoder crashed"})
		f.eventually(job, "the attempt to end", func(r models.JobRow) bool { return r.State == domain.JobStateFailed || r.Attempt == attempt+1 })
		f.app.Advance(services.RetryBackoff[len(services.RetryBackoff)-1])
	}

	failed := f.published[events.JobFailed]()
	if len(failed) != services.MaxAttempts || !failed[services.MaxAttempts-1].Final || failed[0].Final {
		t.Fatalf("JobFailed = %+v, want %d with only the last final", failed, services.MaxAttempts)
	}
	if row := f.job(job); row.State != domain.JobStateFailed {
		t.Fatalf("job = %s, want FAILED", row.State)
	}
	if err := f.jobs.Retry(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if row := f.job(job); row.State != domain.JobStateQueued || row.Attempt != 1 {
		t.Fatalf("after retry job = %s attempt %d, want QUEUED attempt 1", row.State, row.Attempt)
	}
}

// Seeds 23 and 31.
func TestDeletedFileCancelsItsJobOnTheAgent(t *testing.T) {
	for _, reason := range []events.DeleteReason{events.DeleteRemoved, events.DeleteUpgraded} {
		t.Run(string(reason), func(t *testing.T) {
			f := newFixture(t)
			file := f.addFile(h264Movie(0))
			f.cutoff(file, domain.OriginDownload)
			a, _ := f.connect(capableHello("gpu-a"))
			spec := f.lease(a)
			f.beat(a, spec.Job, agentproto.StageUploading, 0)
			if resp := f.put(a.id, spec.Job, 0, []byte("part"), []byte("partial"), false); resp.StatusCode != http.StatusNoContent {
				t.Fatalf("chunk = %d", resp.StatusCode)
			}
			staged := f.job(spec.Job).StagingPath

			f.deliver(events.FileDeleted{MediaFile: file.ID, Title: file.Title, Path: file.Path, Reason: reason})

			if cancel := decodeBody[agentproto.Cancel](t, a.expect(agentproto.TypeCancel)); cancel.Job != spec.Job {
				t.Fatalf("cancel = %+v, want job %s", cancel, spec.Job)
			}
			if job := f.job(spec.Job); job.State != domain.JobStateCancelled {
				t.Fatalf("job = %s, want CANCELLED", job.State)
			}
			if exists(staged) {
				t.Fatal("staged output left behind")
			}
		})
	}
}

func TestRemovedTitleCancelsItsJobs(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)

	f.deliver(events.TitleRemoved{Title: file.Title})

	if job := f.onlyJob(file); job.State != domain.JobStateCancelled || job.Error != services.ReasonTitleRemoved {
		t.Fatalf("job = %s %q, want CANCELLED", job.State, job.Error)
	}
}

// Seed 24.
func TestFileTranscodedTwiceSwapsOnce(t *testing.T) {
	f := newFixture(t)
	file, spec, _ := f.verified()
	transcoded := events.FileTranscoded{MediaFile: file.ID, Path: file.Path, OldSize: file.Size, NewSize: 1}

	f.deliver(transcoded)
	finished := f.job(spec.Job).FinishedAt
	f.deliver(transcoded)

	if job := f.job(spec.Job); job.State != domain.JobStateSwapped || !job.FinishedAt.Equal(*finished) {
		t.Fatalf("job = %+v, want SWAPPED once", job)
	}
}

// Seed 30.
func TestSwapRejectedFailsOrRetriesByReason(t *testing.T) {
	t.Run("source changed fails for good", func(t *testing.T) {
		f := newFixture(t)
		file, spec, _ := f.verified()
		staged := f.job(spec.Job).StagingPath

		f.deliver(events.TranscodeSwapRejected{Job: spec.Job, MediaFile: file.ID, Reason: events.SwapSourceChanged})

		if job := f.job(spec.Job); job.State != domain.JobStateFailed {
			t.Fatalf("job = %s, want FAILED", job.State)
		}
		if exists(staged) {
			t.Fatal("staged output left behind")
		}
	})
	t.Run("hash mismatch retries", func(t *testing.T) {
		f := newFixture(t)
		file, spec, _ := f.verified()

		f.deliver(events.TranscodeSwapRejected{Job: spec.Job, MediaFile: file.ID, Reason: events.SwapHashMismatch})

		if job := f.job(spec.Job); job.State != domain.JobStateQueued || job.Attempt != 2 || job.NotBefore == nil {
			t.Fatalf("job = %+v, want QUEUED attempt 2 after a backoff", job)
		}
	})
}

// Seed 27.
func TestAnotherAgentCantReadTheSource(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	b, _ := f.connect(capableHello("gpu-b"))

	if resp := f.request(b.id, http.MethodGet, spec.Source.URL, nil, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("agent B's download = %d, want 409", resp.StatusCode)
	}
	if resp := f.request(b.id, http.MethodHead, spec.OutputURL, nil, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("agent B's HEAD = %d, want 409", resp.StatusCode)
	}
}

func TestTheOfferedAgentMayFetchBeforeItsAcceptLands(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.offered(a).Spec

	resp := f.request(a.id, http.MethodGet, spec.Source.URL, nil, nil)

	if body := readAll(t, resp); resp.StatusCode != http.StatusOK || len(body) != len(file.content) {
		t.Fatalf("download while OFFERED = %d with %d bytes, want the whole source", resp.StatusCode, len(body))
	}
}

// Seed 33.
func TestRetryGoesToAnotherAgent(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeFailed, Error: "encoder crashed"})
	f.inState(spec.Job, domain.JobStateQueued)
	b, _ := f.connect(capableHello("gpu-b"))

	f.app.Advance(services.RetryBackoff[0])
	f.schedule()

	if job := f.job(spec.Job); job.State != domain.JobStateOffered || *job.AgentID != b.id {
		t.Fatalf("job = %s to %v, want OFFERED to B", job.State, job.AgentID)
	}
}

// A crashed ffmpeg points at the agent's host more than at the file, so the job leaves that agent at once.
func TestACrashSendsTheJobToAnotherAgentAtOnce(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeFailed, Error: "ffmpeg: crashed", Crashed: true})
	f.inState(spec.Job, domain.JobStateQueued)
	b, _ := f.connect(capableHello("gpu-b"))

	f.schedule()

	if job := f.job(spec.Job); job.State != domain.JobStateOffered || *job.AgentID != b.id {
		t.Fatalf("job = %s to %v, want OFFERED to B without a backoff", job.State, job.AgentID)
	}
	if excluded, err := f.onlyJob(file).Excluded(); err != nil || !slices.Contains(excluded, a.id) {
		t.Fatalf("excluded = %v, %v; want agent A", excluded, err)
	}
}

func TestAnAgentFailingAJobTwiceIsExcludedFromIt(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))

	for range services.FailuresBeforeExclusion {
		spec := f.lease(a)
		a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeFailed, Error: "encoder crashed"})
		f.eventually(spec.Job, "requeued", func(r models.JobRow) bool { return r.State == domain.JobStateQueued })
		f.app.Advance(services.RetryBackoff[len(services.RetryBackoff)-1])
	}

	excluded, err := f.onlyJob(file).Excluded()
	if err != nil || !slices.Contains(excluded, a.id) {
		t.Fatalf("excluded = %v, %v; want agent A", excluded, err)
	}
}

func TestLostLeasesDontExcludeTheAgent(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))

	for range services.FailuresBeforeExclusion {
		spec := f.lease(a)
		f.app.Advance(services.DefaultTimings.LeaseTTL + time.Second)
		f.schedule()
		f.inState(spec.Job, domain.JobStateQueued)
		f.app.Advance(services.DefaultTimings.AvoidAgent + time.Second)
	}

	if excluded, _ := f.onlyJob(file).Excluded(); slices.Contains(excluded, a.id) {
		t.Fatalf("excluded = %v, want agent A still allowed after lost leases", excluded)
	}
}

func TestOfferTimeoutRequeuesWithoutAnAttempt(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.offered(a).Spec

	f.app.Advance(services.DefaultTimings.OfferTimeout + time.Second)
	if err := f.jobs.ExpireOffers(context.Background()); err != nil {
		t.Fatal(err)
	}

	if job := f.job(spec.Job); job.State != domain.JobStateQueued || job.Attempt != 1 {
		t.Fatalf("job = %s attempt %d, want QUEUED attempt 1", job.State, job.Attempt)
	}
	a.send(agentproto.TypeJobAccept, agentproto.JobAccept{Job: spec.Job})
	if cancel := decodeBody[agentproto.Cancel](t, a.expect(agentproto.TypeCancel)); cancel.Job != spec.Job {
		t.Fatalf("late accept got %+v, want a cancel", cancel)
	}
}

func TestDeviceBusyRejectPausesTheDeviceUntilItsNextHeartbeat(t *testing.T) {
	f := newFixture(t)
	first, second := f.addFile(h264Movie(0)), f.addFile(h264Movie(0))
	f.cutoff(first, domain.OriginDownload)
	f.cutoff(second, domain.OriginDownload)
	hello := capableHello("gpu-a")
	hello.Mode = agentproto.ModeDirectRead
	a, _ := f.connect(hello)
	rejected := f.offered(a).Spec.Job

	a.send(agentproto.TypeJobReject, agentproto.JobReject{Job: rejected, Reason: agentproto.RejectDeviceBusy})
	if job := f.inState(rejected, domain.JobStateQueued); job.AvoidAgentID != nil {
		t.Fatalf("job kept from agent %s; want only the device paused", *job.AvoidAgentID)
	}
	f.schedule()
	for _, file := range []sourceFile{first, second} {
		if job := f.onlyJob(file); job.State != domain.JobStateQueued {
			t.Fatalf("job %s is %s, want the busy device offered nothing", job.ID, job.State)
		}
	}

	if err := f.jobs.Heartbeat(context.Background(), a.id, agentproto.Heartbeat{ScratchFree: testScratchFree}); err != nil {
		t.Fatal(err)
	}
	if offer := f.offered(a); offer.Spec.Job != rejected {
		t.Fatalf("offered %s after the heartbeat, want the rejected job %s again", offer.Spec.Job, rejected)
	}
}

func TestNotWorthItRecordsASkip(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)

	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeNotWorthIt, Error: "9% smaller"})

	f.inState(spec.Job, domain.JobStateNotWorthIt)
	skipped := f.published[events.TranscodeSkipped]()
	if len(skipped) != 1 || skipped[0].Reason != domain.SkipNotWorthIt {
		t.Fatalf("skips = %+v, want NOT_WORTH_IT", skipped)
	}
	f.cutoff(file, domain.OriginDownload)
	if n := len(f.published[events.JobQueued]()); n != 1 {
		t.Fatalf("JobQueued %d times, want no new job under the same policy", n)
	}
}

func TestStrayJobInAHeartbeatIsCancelled(t *testing.T) {
	f := newFixture(t)
	a, _ := f.connect(capableHello("gpu-a"))
	stray := domain.NewID[domain.JobID]()

	a.send(agentproto.TypeHeartbeat, agentproto.Heartbeat{Jobs: []agentproto.JobHeartbeat{{Job: stray, Stage: agentproto.StageEncoding}}})

	if cancel := decodeBody[agentproto.Cancel](t, a.expect(agentproto.TypeCancel)); cancel.Job != stray {
		t.Fatalf("cancel = %+v, want %s", cancel, stray)
	}
}
