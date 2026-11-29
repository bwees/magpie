package disk_test

import (
	"path/filepath"
	"testing"

	"magpie/internal/adapters/disk"
)

func TestUsageReportsTheFilesystemOfAFolder(t *testing.T) {
	usage, err := disk.NewFileSystem().Usage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if usage.Total <= 0 || usage.Free < 0 || usage.Free > usage.Total {
		t.Errorf("usage = %+v, want 0 <= free <= total and total > 0", usage)
	}
}

func TestUsageOfAMissingFolderFails(t *testing.T) {
	if _, err := disk.NewFileSystem().Usage(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("Usage of a missing folder succeeded")
	}
}
