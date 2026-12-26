package transcode_test

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/services"
)

const (
	uhdWidth  = 3840
	uhdHeight = 2160
)

func withVideo(info domain.MediaInfo, codec string, mbps int) domain.MediaInfo {
	info.Streams = slices.Clone(info.Streams)
	info.Streams[0].Codec = codec
	info.BitrateKbps = mbps * domain.KbpsPerMbps
	return info
}

func uhd(info domain.MediaInfo) domain.MediaInfo {
	info.Width, info.Height = uhdWidth, uhdHeight
	return info
}

// Seed 3.
func TestCutoffQueuesATargetCodecFileOverItsCap(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(uhd(withVideo(h264Movie(0), domain.VideoCodecHEVC, 38)))

	f.cutoff(file, domain.OriginDownload)

	if job := f.onlyJob(file); job.State != domain.JobStateQueued || job.MaxRateKbps != domain.DefaultCap2160Mbps*domain.KbpsPerMbps {
		t.Fatalf("job = %+v, want QUEUED at the 2160p cap", job)
	}
}

// Seed 4.
func TestCutoffSkipsALowBitrateSourceBelowHalfItsCap(t *testing.T) {
	f := newFixture(t)
	low := f.addFile(withVideo(h264Movie(0), "h264", 4))
	enough := f.addFile(withVideo(h264Movie(0), "h264", 6))

	f.cutoff(low, domain.OriginDownload)
	f.cutoff(enough, domain.OriginDownload)

	if skips := f.skips(domain.SkipLowBitrate); len(skips) != 1 || skips[0].MediaFile != low.ID {
		t.Fatalf("LOW_BITRATE skips = %+v, want one for the 4 Mbps file", skips)
	}
	if jobs := f.jobsOf(low); len(jobs) != 0 {
		t.Fatalf("the 4 Mbps file has %d jobs, want none", len(jobs))
	}
	f.onlyJob(enough)
}

func TestLowBitrateSkipFollowsItsSwitchAndPercentage(t *testing.T) {
	f := newFixture(t)
	f.setPolicy(func(p *domain.TranscodePolicy) { p.LowBitratePct = 30 })
	file := f.addFile(withVideo(h264Movie(0), "h264", 4))

	f.cutoff(file, domain.OriginDownload)
	f.onlyJob(file)

	f.setPolicy(func(p *domain.TranscodePolicy) { p.SkipLowBitrate = false })
	other := f.addFile(withVideo(h264Movie(0), "h264", 1))
	f.cutoff(other, domain.OriginDownload)
	f.onlyJob(other)
}

// Seed 5.
func TestCutoffSkipsDynamicHDRAndKeepsHDR10(t *testing.T) {
	for _, hdr := range []domain.HDRFormat{domain.HDRDolbyVision, domain.HDR10Plus} {
		t.Run(string(hdr), func(t *testing.T) {
			f := newFixture(t)
			info := uhd(withVideo(h264Movie(0), domain.VideoCodecHEVC, 60))
			info.HDR = hdr
			file := f.addFile(info)

			f.cutoff(file, domain.OriginDownload)

			if skips := f.skips(domain.SkipHDRDynamic); len(skips) != 1 {
				t.Fatalf("HDR_DYNAMIC skips = %+v, want one", skips)
			}
		})
	}

	f := newFixture(t)
	info := uhd(withVideo(h264Movie(0), domain.VideoCodecHEVC, 60))
	info.HDR = domain.HDR10
	file := f.addFile(info)
	f.cutoff(file, domain.OriginDownload)
	if job := f.onlyJob(file); !job.HDR10 {
		t.Fatalf("job = %+v, want HDR10 kept", job)
	}
	a, _ := f.connect(capableHello("gpu-a"))
	if offer := f.offered(a); !offer.Spec.Transcode.HDR10 {
		t.Fatalf("offer = %+v, want HDR10", offer.Spec.Transcode)
	}
}

// Seed 6.
func TestCutoffSkipsAnExcludedTitleAndIncludingQueuesIt(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	excluded := services.Exclusion{Scope: domain.ExcludeTitle, Ref: string(file.Title)}
	if err := f.jobs.Exclude(context.Background(), excluded); err != nil {
		t.Fatal(err)
	}

	f.cutoff(file, domain.OriginDownload)

	if skips := f.skips(domain.SkipExcluded); len(skips) != 1 {
		t.Fatalf("EXCLUDED skips = %+v, want one", skips)
	}
	if err := f.jobs.Include(context.Background(), excluded); err != nil {
		t.Fatal(err)
	}
	f.onlyJob(file)
}

func TestExcludingATitleCancelsItsQueuedJob(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)

	if err := f.jobs.Exclude(context.Background(), services.Exclusion{Scope: domain.ExcludeTitle, Ref: string(file.Title)}); err != nil {
		t.Fatal(err)
	}

	if job := f.onlyJob(file); job.State != domain.JobStateCancelled {
		t.Fatalf("job = %s, want CANCELLED", job.State)
	}
	if skips := f.skips(domain.SkipExcluded); len(skips) != 1 {
		t.Fatalf("EXCLUDED skips = %+v, want one", skips)
	}
}

func TestExcludedRootFolderSkipsItsFilesOnTheNextSweep(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)

	if err := f.jobs.Exclude(context.Background(), services.Exclusion{Scope: domain.ExcludeRootFolder, Ref: file.RootFolder + "/"}); err != nil {
		t.Fatal(err)
	}
	f.settle()

	if job := f.onlyJob(file); job.State != domain.JobStateCancelled {
		t.Fatalf("job = %s, want CANCELLED once its root folder is excluded", job.State)
	}
}

// Seed 9.
func TestNoCapableAgentSkipsUntilOneConnects(t *testing.T) {
	f := newFixture(t)
	f.setPolicy(func(p *domain.TranscodePolicy) { p.TargetCodec = domain.TargetAV110 })
	file := f.addFile(h264Movie(0))

	f.cutoff(file, domain.OriginDownload)

	if skips := f.skips(domain.SkipNoCapableAgent); len(skips) != 1 {
		t.Fatalf("NO_CAPABLE_AGENT skips = %+v, want one", skips)
	}
	f.connect(capableHello("hevc-only"))
	f.settle()
	if jobs := f.jobsOf(file); len(jobs) != 0 {
		t.Fatalf("an HEVC-only agent queued %d jobs", len(jobs))
	}

	hello := capableHello("av1-box")
	hello.Devices[0].Capabilities = []agentproto.CapabilityResult{{Capability: domain.CapEncAV110, OK: true}}
	f.connect(hello)
	f.settle()

	if job := f.onlyJob(file); job.State != domain.JobStateQueued || job.TargetCodec != domain.TargetAV110 {
		t.Fatalf("job = %+v, want an AV1 job queued", job)
	}
	if n := len(f.skips(domain.SkipNoCapableAgent)); n != 1 {
		t.Fatalf("NO_CAPABLE_AGENT published %d times, want once", n)
	}
}

func TestCapabilitiesChangedLiftsANoCapableAgentSkip(t *testing.T) {
	f := newFixture(t)
	f.setPolicy(func(p *domain.TranscodePolicy) { p.TargetCodec = domain.TargetAV110 })
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))

	report := capableHello("gpu-a").Devices[0]
	report.Capabilities = []agentproto.CapabilityResult{{Capability: domain.CapEncAV110, OK: true}}
	a.changeCapabilities(report)
	f.settle()

	f.onlyJob(file)
}

// Seed 19.
func TestNotWorthItStaysSkippedUntilThePolicyChanges(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))
	spec := f.lease(a)
	a.send(agentproto.TypeJobResult, agentproto.JobResult{Job: spec.Job, Outcome: agentproto.OutcomeNotWorthIt, Error: "9% smaller"})
	f.inState(spec.Job, domain.JobStateNotWorthIt)

	if err := f.jobs.RequestSweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if jobs := f.jobsOf(file); len(jobs) != 1 {
		t.Fatalf("a sweep under the same policy queued it again: %d jobs", len(jobs))
	}

	f.setPolicy(func(p *domain.TranscodePolicy) { p.MinSavingPct = 10 })
	f.settle()
	jobs := f.jobsOf(file)
	if len(jobs) != 2 || jobs[1].State != domain.JobStateQueued {
		t.Fatalf("jobs = %+v, want a new job queued under the new policy", jobs)
	}
}

func TestSweepWorksThroughTheBacklogInBatches(t *testing.T) {
	f := newFixture(t)
	files := make([]sourceFile, 0, services.SweepBatch+1)
	for range services.SweepBatch + 1 {
		file := f.addFile(withVideo(h264Movie(0), "h264", 1))
		f.cutoff(file, domain.OriginLibraryScan)
		files = append(files, file)
	}

	f.setPolicy(func(p *domain.TranscodePolicy) { p.SkipLowBitrate = false })
	f.settle()
	if sweeps := f.app.Jobs[services.SweepBacklog](); len(sweeps) != 2 || sweeps[1].After == "" {
		t.Fatalf("sweeps = %+v, want one batch and then the next one", sweeps)
	}
	f.app.Advance(services.SweepPause)

	for _, file := range files {
		f.onlyJob(file)
	}
}

func TestATranscodedFileIsANoOpUnderTheSamePolicy(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginDownload)
	job := f.onlyJob(file)
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		_, err := repositories.MoveJob(f.db.Conn(ctx), job.ID, []domain.JobState{domain.JobStateQueued}, map[string]any{"state": domain.JobStateSwapped})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	f.cutoff(file, domain.OriginDownload)

	if jobs := f.jobsOf(file); len(jobs) != 1 {
		t.Fatalf("jobs = %d, want the swapped one only", len(jobs))
	}
	if n := len(f.published[events.TranscodeSkipped]()); n != 0 {
		t.Fatalf("published %d skips for a transcoded file", n)
	}
}

func TestAPolicyChangeReplansQueuedJobsAndCancelsThoseNowSkipped(t *testing.T) {
	f := newFixture(t)
	f.knownEncoder(domain.CapEncAV110)
	movie := f.addFile(h264Movie(0))
	hevc := f.addFile(withVideo(h264Movie(0), domain.VideoCodecHEVC, 12))
	f.cutoff(movie, domain.OriginDownload)
	f.cutoff(hevc, domain.OriginDownload)

	f.setPolicy(func(p *domain.TranscodePolicy) {
		p.TargetCodec = domain.TargetAV110
		p.CapsMbps[domain.Resolution1080] = 15
	})
	f.settle()

	if job := f.onlyJob(movie); job.TargetCodec != domain.TargetAV110 || job.MaxRateKbps != 15*domain.KbpsPerMbps {
		t.Fatalf("job = %+v, want it moved to AV1 at 15 Mbps", job)
	}
	f.setPolicy(func(p *domain.TranscodePolicy) { p.CapsMbps[domain.Resolution1080] = 20 })
	f.settle()
	if job := f.onlyJob(hevc); job.State != domain.JobStateQueued {
		t.Fatalf("HEVC file job = %s; an AV1 target still transcodes it", job.State)
	}
	f.setPolicy(func(p *domain.TranscodePolicy) { p.TargetCodec = domain.TargetHEVC10 })
	f.settle()
	if job := f.onlyJob(hevc); job.State != domain.JobStateCancelled {
		t.Fatalf("HEVC file job = %s, want CANCELLED once HEVC is the target again and it is under 20 Mbps", job.State)
	}
}

func TestTurningTranscodingOffHoldsTheQueue(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.setPolicy(func(p *domain.TranscodePolicy) { p.Enabled = false })

	f.cutoff(file, domain.OriginDownload)
	if jobs := f.jobsOf(file); len(jobs) != 0 {
		t.Fatalf("queued %d jobs while transcoding is off", len(jobs))
	}

	f.setPolicy(func(p *domain.TranscodePolicy) { p.Enabled = true })
	f.settle()
	job := f.onlyJob(file)
	f.setPolicy(func(p *domain.TranscodePolicy) { p.Enabled = false })
	a, _ := f.connect(capableHello("gpu-a"))
	f.schedule()
	if got := f.job(job.ID); got.State != domain.JobStateQueued {
		t.Fatalf("job = %s, want it held while transcoding is off", got.State)
	}
	f.setPolicy(func(p *domain.TranscodePolicy) { p.Enabled = true })
	f.offered(a)
}

// Seed 21.
func TestDownloadJobGoesAheadOfAnEarlierMigrationJob(t *testing.T) {
	f := newFixture(t)
	migrated := f.addFile(h264Movie(0))
	downloaded := f.addFile(h264Movie(0))
	f.cutoff(migrated, domain.OriginMigration)
	f.app.Advance(time.Second)
	f.cutoff(downloaded, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))

	offer := f.offered(a)

	if offer.Spec.Job != f.onlyJob(downloaded).ID {
		t.Fatalf("offered %s, want the DOWNLOAD job first", offer.Spec.Job)
	}
	if offer.Prefetch {
		t.Fatal("the DOWNLOAD job came as a prefetch")
	}
}

// Seed 32.
func TestOfferKeepsTheTitlesWantedAndOriginalLanguages(t *testing.T) {
	f := newFixture(t)
	info := h264Movie(0)
	info.Streams = []domain.Stream{
		{Index: 0, Kind: domain.StreamVideo, Codec: "h264", BitDepth: 8},
		{Index: 1, Kind: domain.StreamAudio, Codec: "eac3", Language: "en"},
		{Index: 2, Kind: domain.StreamAudio, Codec: "aac", Language: "ja"},
		{Index: 3, Kind: domain.StreamAudio, Codec: "ac3", Language: "fr"},
		{Index: 4, Kind: domain.StreamSubtitle, Codec: "subrip", Language: "fr"},
		{Index: 5, Kind: domain.StreamSubtitle, Codec: "hdmv_pgs_subtitle", Language: "en", Image: true},
		{Index: 6, Kind: domain.StreamSubtitle, Codec: "subrip", Language: "und"},
	}
	file := f.addFile(info)
	title, err := f.app.Get[*repositories.CatalogRepository]().Title(context.Background(), file.Title)
	if err != nil {
		t.Fatal(err)
	}
	title.OriginalLanguage = "ja"
	f.catalog.PutTitle(title)
	f.catalog.SetGlobalLanguages([]domain.WantedLanguage{{Language: "fr"}})
	f.catalog.SetLanguageOverride(file.Title, []domain.WantedLanguage{{Language: "en"}})
	f.cutoff(file, domain.OriginDownload)
	a, _ := f.connect(capableHello("gpu-a"))

	params := f.offered(a).Spec.Transcode

	if !slices.Equal(params.KeepAudio, []int{1, 2}) || !slices.Equal(params.KeepSubs, []int{5, 6}) {
		t.Fatalf("kept audio %v and subs %v, want [1 2] and [5 6]", params.KeepAudio, params.KeepSubs)
	}
}

func TestOfferUsesTheCalibratedPresetOrTheEncodersOverride(t *testing.T) {
	f := newFixture(t)
	f.setPolicy(func(p *domain.TranscodePolicy) {
		p.Preset = domain.PresetSmall
		p.EncoderOverrides = map[string]int{services.EncoderHEVCQSV: 20}
	})
	first := f.addFile(h264Movie(0))
	second := f.addFile(h264Movie(0))
	f.cutoff(first, domain.OriginDownload)
	f.cutoff(second, domain.OriginDownload)
	nvidia, _ := f.connect(capableHello("gpu-nvidia"))
	intelHello := capableHello("gpu-intel")
	intelHello.Devices[0].Vendor = agentproto.VendorIntel
	intel, _ := f.connect(intelHello)

	f.schedule()
	nvenc := decodeBody[agentproto.JobOffer](t, nvidia.expect(agentproto.TypeJobOffer)).Spec.Transcode
	qsv := decodeBody[agentproto.JobOffer](t, intel.expect(agentproto.TypeJobOffer)).Spec.Transcode

	small := strconv.Itoa(domain.Calibration.Encoders[services.EncoderHEVCNVENC].Presets[domain.PresetSmall])
	if nvenc.Encoder != services.EncoderHEVCNVENC || nvenc.EncoderArgs["cq"] != small || nvenc.EncoderArgs["rc"] != "vbr" {
		t.Fatalf("NVENC args = %v, want cq %s", nvenc.EncoderArgs, small)
	}
	if qsv.Encoder != services.EncoderHEVCQSV || qsv.EncoderArgs["global_quality"] != "20" {
		t.Fatalf("QSV args = %v, want the override 20", qsv.EncoderArgs)
	}
}

func TestDecideFollowsTheRulesInOrder(t *testing.T) {
	policy := repositories.PolicyKey.Default
	h264 := withVideo(h264Movie(0), "h264", 12)
	dolby := uhd(h264)
	dolby.HDR = domain.HDRDolbyVision
	noBitrate := withVideo(h264Movie(0), "h264", 0)
	cases := []struct {
		name  string
		facts domain.FileFacts
		want  domain.PolicyResult
		skip  domain.SkipReason
	}{
		{"excluded wins over dynamic HDR", domain.FileFacts{Info: dolby, Excluded: true, CapableAgentSeen: true}, domain.ResultSkip, domain.SkipExcluded},
		{"dynamic HDR wins over done", domain.FileFacts{Info: dolby, DoneUnderPolicy: true, CapableAgentSeen: true}, domain.ResultSkip, domain.SkipHDRDynamic},
		{"done", domain.FileFacts{Info: h264, DoneUnderPolicy: true}, domain.ResultDone, ""},
		{"low bitrate wins over no agent", domain.FileFacts{Info: withVideo(h264, "h264", 1)}, domain.ResultSkip, domain.SkipLowBitrate},
		{"no capable agent", domain.FileFacts{Info: h264}, domain.ResultSkip, domain.SkipNoCapableAgent},
		{"unknown bitrate is transcoded", domain.FileFacts{Info: noBitrate, CapableAgentSeen: true}, domain.ResultQueue, ""},
		{"queue", domain.FileFacts{Info: h264, CapableAgentSeen: true}, domain.ResultQueue, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := policy.Decide(c.facts)
			if got.Result != c.want || got.Skip != c.skip {
				t.Fatalf("decide = %+v, want %s %s", got, c.want, c.skip)
			}
		})
	}
}

func TestHashIgnoresTheOnSwitchAndEmptyOverrides(t *testing.T) {
	on := repositories.PolicyKey.Default
	off := on
	off.Enabled = false
	off.EncoderOverrides = nil
	if on.Hash() != off.Hash() {
		t.Fatal("turning transcoding off changed the policy hash")
	}
	changed := on
	changed.MinSavingPct++
	if changed.Hash() == on.Hash() {
		t.Fatal("a new minimum saving kept the policy hash")
	}
}
