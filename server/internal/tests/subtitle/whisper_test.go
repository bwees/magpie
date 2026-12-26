package subtitle_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/events"
)

const (
	stagedSubtitle = "/tv/Show (2011)/.magpie-staging/job.srt"
	whisperSidecar = "/tv/Show (2011)/Season 01/Show S01E02.en.srt"
	sweepInterval  = 7 * time.Hour
	attemptsLimit  = 3
)

var whisperSRT = []byte("1\n00:00:05,000 --> 00:00:06,000\nHello\n")

// newWhisperHarness is a harness with the Whisper fallback on; it is off by default.
func newWhisperHarness(t *testing.T, global ...domain.Language) *harness {
	t.Helper()
	h := newHarness(t, global...)
	h.setWhisper(true)
	return h
}

// Seed 5.
func TestNoMatchInTheOriginalLanguageAsksWhisperOnce(t *testing.T) {
	h := newWhisperHarness(t, english)
	file := h.episodeFile()
	h.imported(file)

	want := events.RunAgentJob{Kind: domain.JobKindWhisper, MediaFile: file.ID, Language: english, Model: domain.WhisperModelLargeV3Turbo}
	if jobs := h.agentJobs(); len(jobs) != 1 || jobs[0] != want {
		t.Fatalf("RunAgentJob = %+v, want once %+v", jobs, want)
	}
	if status := h.wanted(file.ID, english); status != domain.WantedStatusWaitingWhisper {
		t.Fatalf("English = %s, want WAITING_WHISPER", status)
	}
	if missing := h.app.Events[events.SubtitleMissing](); len(missing) != 0 {
		t.Errorf("SubtitleMissing = %+v, want none while Whisper runs", missing)
	}
	if settled := h.app.Events[events.CoverageSettled](); len(settled) != 0 {
		t.Errorf("CoverageSettled = %+v, want none while Whisper runs", settled)
	}

	h.app.Advance(sweepInterval)
	if n := len(h.agentJobs()); n != 1 {
		t.Errorf("RunAgentJob sent %d times after a sweep, want once", n)
	}
}

func TestAForcedTrackIsNotWhispered(t *testing.T) {
	h := newWhisperHarness(t)
	h.catalog.SetGlobalLanguages([]domain.WantedLanguage{{Language: english, Forced: true}})
	file := h.episodeFile()
	h.imported(file)

	if jobs := h.agentJobs(); len(jobs) != 1 {
		t.Fatalf("RunAgentJob = %+v, want one for the regular track only", jobs)
	}
	if got := h.coverage(file.ID); got[string(english)+"+forced"] != domain.CoverageMissing {
		t.Errorf("coverage = %v, want the forced track missing", got)
	}
}

// Seed 17.
func TestWhisperUsesTheConfiguredModel(t *testing.T) {
	h := newWhisperHarness(t, english)
	cfg, err := h.service.Settings(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.WhisperModel = domain.WhisperModelMedium
	if err := h.service.SetSettings(h.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	h.imported(h.movieFile())

	if jobs := h.agentJobs(); len(jobs) != 1 || jobs[0].Model != domain.WhisperModelMedium {
		t.Fatalf("RunAgentJob = %+v, want the medium model", jobs)
	}
}

// Seed 7.
func TestRepeatedWhisperResultStoresOneUnsyncedSidecar(t *testing.T) {
	h := newWhisperHarness(t, english)
	file := h.episodeFile()
	h.imported(file)
	h.sidecars.Put(stagedSubtitle, whisperSRT)
	job := domain.NewID[domain.JobID]()

	h.whisperDone(file.ID, job)
	h.whisperDone(file.ID, job)

	if content, ok := h.sidecars.Read(whisperSidecar); !ok || string(content) != string(whisperSRT) {
		t.Fatalf("sidecar = %q, %v; want the Whisper subtitle", content, ok)
	}
	if paths := h.sidecars.Paths(); len(paths) != 1 {
		t.Errorf("files = %v, want the staged subtitle moved", paths)
	}
	added := h.app.Events[events.SubtitleAdded]()
	want := events.SubtitleAdded{MediaFile: file.ID, Title: h.show.ID, Episodes: []domain.EpisodeID{h.episode.ID}, Language: english, Source: domain.SourceWhisper}
	if len(added) != 1 || !reflect.DeepEqual(added[0], want) {
		t.Fatalf("SubtitleAdded = %+v, want once %+v", added, want)
	}
	if subs := h.view(file.ID).Subtitles; len(subs) != 1 || subs[0].Synced || subs[0].Source != domain.SourceWhisper {
		t.Fatalf("subtitles = %+v, want one unsynced Whisper row", subs)
	}
	if n := h.syncer.Called(fakes.SyncerSync); n != 0 {
		t.Errorf("synced %d times, want Whisper output never synced", n)
	}
	settled := h.app.Events[events.CoverageSettled]()
	if len(settled) != 1 || !slices.Equal(settled[0].Satisfied, []domain.Language{english}) {
		t.Errorf("CoverageSettled = %+v, want English satisfied once", settled)
	}
}

func TestWhisperResultForAFoundTrackIsDropped(t *testing.T) {
	h := newWhisperHarness(t, english)
	file := h.episodeFile()
	h.imported(file)
	h.os.AddCandidates(h.episodeQuery(english), perfectEpisode(50, english))
	h.os.SetContent(50, srt)
	if _, err := h.service.Download(h.ctx, file.ID, english, false, 50); err != nil {
		t.Fatal(err)
	}
	h.sidecars.Put(stagedSubtitle, whisperSRT)

	h.whisperDone(file.ID, domain.NewID[domain.JobID]())

	if content, _ := h.sidecars.Read(whisperSidecar); string(content) != string(srt) {
		t.Errorf("sidecar = %q, want the OpenSubtitles one kept", content)
	}
	if _, staged := h.sidecars.Read(stagedSubtitle); staged {
		t.Error("the staged subtitle was left behind")
	}
}

func TestWhisperFailureMarksTheLanguageMissingAndTheSweepRetriesThreeTimes(t *testing.T) {
	h := newWhisperHarness(t, english)
	file := h.episodeFile()
	h.imported(file)

	h.whisperFailed(file.ID, false)
	if status := h.wanted(file.ID, english); status != domain.WantedStatusWaitingWhisper {
		t.Fatalf("English = %s after a retryable failure, want still WAITING_WHISPER", status)
	}

	for range attemptsLimit {
		h.whisperFailed(file.ID, true)
		h.app.Advance(sweepInterval)
	}

	if n := len(h.agentJobs()); n != attemptsLimit {
		t.Fatalf("RunAgentJob sent %d times, want %d", n, attemptsLimit)
	}
	if status := h.wanted(file.ID, english); status != domain.WantedStatusMissing {
		t.Fatalf("English = %s, want MISSING once Whisper's attempts ran out", status)
	}
	missing := h.app.Events[events.SubtitleMissing]()
	want := events.SubtitleMissing{MediaFile: file.ID, Language: english, Reason: events.MissingWhisperFailed}
	if len(missing) != 1 || missing[0] != want {
		t.Fatalf("SubtitleMissing = %+v, want once %+v", missing, want)
	}
}

func TestWhisperResultWithoutItsStagedFileCountsAsAFailure(t *testing.T) {
	h := newWhisperHarness(t, english)
	file := h.episodeFile()
	h.imported(file)

	h.whisperDone(file.ID, domain.NewID[domain.JobID]())

	if got := h.coverage(file.ID); got[string(english)] != domain.CoverageMissing {
		t.Fatalf("coverage = %v, want English missing", got)
	}
	missing := h.app.Events[events.SubtitleMissing]()
	if len(missing) != 1 || missing[0].Reason != events.MissingWhisperFailed {
		t.Fatalf("SubtitleMissing = %+v, want WHISPER_FAILED", missing)
	}
}
