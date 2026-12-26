package library_test

import (
	"testing"

	"magpie/internal/services"
)

// Seed library #23.
func TestAFileWithoutAnETagIsStampedFromDiskAndSwapsIn(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	f.unstampETags(t)

	f.app.Enqueue(services.RestampETags{})

	if f.etag(t, file) == "" {
		t.Fatal("the file still has no ETag")
	}
	f.app.Deliver(t, f.stage(t, file))
	if got := f.rejections(t); len(got) != 0 {
		t.Fatalf("rejections = %+v, want none", got)
	}
}

func TestRestampingKeepsStoredETags(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	stored := f.etag(t, file)

	f.app.Enqueue(services.RestampETags{})

	if got := f.etag(t, file); got != stored {
		t.Fatalf("ETag = %q, want the stored %q", got, stored)
	}
}

func TestRestampingSkipsAFileGoneFromDisk(t *testing.T) {
	f := newImportFixture(t, oneDevice)
	file := f.importMP4(t, "h264 original")
	if err := f.files.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	f.unstampETags(t)

	f.app.Enqueue(services.RestampETags{})

	if got := f.etag(t, file); got != "" {
		t.Fatalf("ETag = %q, want none for a missing file", got)
	}
}
