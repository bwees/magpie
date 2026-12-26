package transcode_test

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/services"
)

const testStagingDir = ".magpie-staging"

var stagedBytes = []byte("staged output")

// captureLogs sends slog's default logger to a buffer for the rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestStagingSweepRemovesOrphansAndKeepsWhatJobsNeed(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.root, testStagingDir)
	kept := map[string]string{}
	for _, state := range []domain.JobState{
		domain.JobStateQueued, domain.JobStateOffered, domain.JobStateLeased, domain.JobStateFetching, domain.JobStateEncoding,
		domain.JobStateUploading, domain.JobStateVerifying, domain.JobStateVerified,
	} {
		kept[string(state)] = f.stagedJob(dir, domain.JobKindTranscode, state, true)
	}
	kept["COMPLETED Whisper subtitle Subtitles hasn't moved"] = f.stagedJob(dir, domain.JobKindWhisper, domain.JobStateCompleted, true)
	foreign := filepath.Join(dir, "not-a-job.mkv")
	f.writeStaged(foreign)
	kept["a file Transcode didn't name"] = foreign

	removed := map[string]string{}
	for _, state := range []domain.JobState{domain.JobStateSwapped, domain.JobStateFailed, domain.JobStateNotWorthIt, domain.JobStateCancelled} {
		removed[string(state)] = f.stagedJob(dir, domain.JobKindTranscode, state, true)
	}
	removed["FAILED Whisper subtitle"] = f.stagedJob(dir, domain.JobKindWhisper, domain.JobStateFailed, true)
	unknown := services.StagedPath(dir, domain.NewID[domain.JobID](), domain.JobKindTranscode)
	f.writeStaged(unknown)
	removed["a job that no longer exists"] = unknown
	logs := captureLogs(t)

	if err := f.jobs.SweepStaging(context.Background()); err != nil {
		t.Fatal(err)
	}

	for what, path := range kept {
		if !exists(path) {
			t.Errorf("removed the staged file of %s", what)
		}
	}
	for what, path := range removed {
		if exists(path) {
			t.Errorf("kept the staged file of %s", what)
		}
		if !strings.Contains(logs.String(), "level=INFO") || !strings.Contains(logs.String(), path) {
			t.Errorf("no INFO log names the removed %s", path)
		}
	}
}

func TestStagingSweepSkipsAMissingStagingDir(t *testing.T) {
	f := newFixture(t)
	gone := filepath.Join(t.TempDir(), "unmounted", testStagingDir)
	f.stagedJob(gone, domain.JobKindTranscode, domain.JobStateFailed, false)
	present := filepath.Join(f.root, testStagingDir)
	orphan := f.stagedJob(present, domain.JobKindTranscode, domain.JobStateCancelled, true)

	if err := f.jobs.SweepStaging(context.Background()); err != nil {
		t.Fatal(err)
	}

	if exists(orphan) {
		t.Fatal("a missing staging dir stopped the sweep of the others")
	}
}
