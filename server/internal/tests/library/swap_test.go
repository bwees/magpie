package library_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
)

const movieRuntime = 2 * time.Hour

func movieStreams() []domain.Stream {
	return []domain.Stream{
		{Index: 0, Kind: domain.StreamVideo, Codec: "h264"},
		{Index: 1, Kind: domain.StreamAudio, Codec: "aac", Language: "en"},
		{Index: 2, Kind: domain.StreamSubtitle, Codec: "mov_text", Language: "en"},
	}
}

// Seed library #9.
func TestAVerifiedTranscodeIsSwappedIn(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)

	f.app.Deliver(t, v)

	got, err := f.repo.File(context.Background(), file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.Path, ".mkv") || !got.Transcoded || got.OSHash != file.OSHash || got.ReleaseName != file.ReleaseName {
		t.Fatalf("file = %+v, want an .mkv marked transcoded with the original OSHash", got)
	}
	if f.files.Exists(file.Path) || f.files.Exists(v.StagedPath) || !f.files.Exists(got.Path) {
		t.Fatal("want the .mp4 and the staged file gone and the .mkv in place")
	}
	if got.MediaInfo.Streams[0].Codec != domain.VideoCodecHEVC {
		t.Fatalf("media info = %+v, want the transcode's", got.MediaInfo)
	}
	transcoded := f.app.Events[events.FileTranscoded]()
	if len(transcoded) != 1 || transcoded[0].Path != got.Path || transcoded[0].OldSize != file.Size || transcoded[0].NewSize != got.Size {
		t.Fatalf("FileTranscoded = %+v", transcoded)
	}
	if refreshed := f.jellyfin.Refreshed(); !slices.Contains(refreshed, filepath.Dir(got.Path)) {
		t.Fatalf("Jellyfin refreshed %v, want the swapped file's folder", refreshed)
	}
	source, err := f.repo.SourceForProcessing(context.Background(), file.ID)
	if err != nil || source.ETag == v.SourceETag {
		t.Fatalf("ETag after the swap = %q, %v; want a new one", source.ETag, err)
	}

	f.app.Deliver(t, v)
	if n := len(f.app.Events[events.FileTranscoded]()) + len(f.rejections(t)); n != 1 {
		t.Fatalf("a second swap published %d more events, want none", n-1)
	}
}

// Seed library #10.
func TestATranscodeOfAChangedFileIsRejected(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)
	if err := f.files.WriteFile(file.Path, []byte("upgraded in place")); err != nil {
		t.Fatal(err)
	}

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 1 || got[0].Reason != events.SwapSourceChanged || got[0].Job != v.Job {
		t.Fatalf("rejections = %+v, want SOURCE_CHANGED", got)
	}
	if content, _ := f.files.ReadFile(file.Path); string(content) != "upgraded in place" {
		t.Fatal("the file was touched")
	}
	if f.files.Exists(v.StagedPath) {
		t.Fatal("the staged file was kept")
	}
}

// Seed library #22. An NFS share gets a new device number each time a node mounts it, so the server
// moving to another node doesn't change the file.
func TestATranscodeIsSwappedInAfterTheLibraryIsRemounted(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)
	f.files.Remount("/data", remountedDevice)

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 0 {
		t.Fatalf("rejections = %+v, want none", got)
	}
	if got, _ := f.repo.File(context.Background(), file.ID); !got.Transcoded {
		t.Fatalf("file = %+v, want it transcoded", got)
	}
}

// Seed library #11.
func TestATranscodeWithTheWrongHashIsRejected(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)
	v.SHA256 = strings.Repeat("0", len(v.SHA256))

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 1 || got[0].Reason != events.SwapHashMismatch {
		t.Fatalf("rejections = %+v, want HASH_MISMATCH", got)
	}
	if got, _ := f.repo.File(context.Background(), file.ID); got.Transcoded || got.Path != file.Path {
		t.Fatalf("file = %+v, want it untouched", got)
	}
}

func TestATranscodeMissingAStreamIsRejected(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)
	v.Stats.DroppedSubs = []int{2}

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 1 || got[0].Reason != events.SwapProbeFailed || got[0].Detail == "" {
		t.Fatalf("rejections = %+v, want PROBE_FAILED with a detail", got)
	}
}

func TestATranscodeThatDropsTheCoverArtIsSwappedIn(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	cover := domain.Stream{Index: 3, Kind: domain.StreamVideo, Codec: "mjpeg"}
	file := f.importMP4With(t, "h264 original", append(movieStreams(), cover))
	v := f.stage(t, file)

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 0 {
		t.Fatalf("rejections = %+v, want none", got)
	}
	if got, _ := f.repo.File(context.Background(), file.ID); !got.Transcoded {
		t.Fatalf("file = %+v, want it transcoded", got)
	}
}

func TestATranscodeOfADeletedFileIsRejected(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	v := f.stage(t, file)
	v.MediaFile = domain.NewID[domain.MediaFileID]()

	f.app.Deliver(t, v)

	if got := f.rejections(t); len(got) != 1 || got[0].Reason != events.SwapFileGone {
		t.Fatalf("rejections = %+v, want FILE_GONE", got)
	}
}

// Seed library #18.
func TestSourceForProcessingFollowsTheFileOnDisk(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	first := f.importMP4(t, "first release")
	ctx := context.Background()

	source, err := f.repo.SourceForProcessing(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	info := f.stat(t, first.Path)
	if source.Path != first.Path || source.Size != info.Size || source.StagingDir != filepath.Join(f.layout.movies, repositories.StagingDirName) {
		t.Fatalf("source = %+v", source)
	}
	if same, err := f.files.SameDevice(filepath.Dir(source.StagingDir), source.Path); err != nil || !same {
		t.Fatalf("staging dir on the same device = %v, %v", same, err)
	}

	upgrade := f.importMP4(t, "the upgrade")
	replaced, err := f.repo.SourceForProcessing(ctx, upgrade.ID)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Path != source.Path || replaced.ETag == source.ETag {
		t.Fatalf("after the upgrade ETag = %q, before %q; want a new one at the same path", replaced.ETag, source.ETag)
	}
}
