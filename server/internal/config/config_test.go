package config

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestTheBaseURLMustBeAbsolute(t *testing.T) {
	for raw, valid := range map[string]bool{
		"": true, "https://magpie.example.com/base": true,
		"magpie.local": false, "/relative": false, "ftp://magpie.local": false, "https://": false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := (Config{BaseURL: *u}).Validate(); (err == nil) != valid {
			t.Errorf("%q: err = %v, want valid = %v", raw, err, valid)
		}
	}
}

func TestPrepareCreatesAMissingDataDir(t *testing.T) {
	want := filepath.Join(t.TempDir(), "nested", "data")

	dir, err := Config{DataDir: want}.PrepareDataDir()

	if err != nil || dir != want {
		t.Fatalf("dir = %q, %v, want %q", dir, err, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("the data dir does not exist: %v", err)
	}
}

func TestPrepareRefusesADataDirThatIsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := (Config{DataDir: file}).PrepareDataDir(); !errors.Is(err, ErrDataDirNotWritable) {
		t.Fatalf("err = %v, want ErrDataDirNotWritable", err)
	}
}

func TestPrepareRefusesANetworkFilesystem(t *testing.T) {
	detectFilesystem = func(string) (string, bool, error) { return "nfs", true, nil }
	t.Cleanup(func() { detectFilesystem = filesystemType })

	if _, err := (Config{DataDir: t.TempDir()}).PrepareDataDir(); !errors.Is(err, ErrNetworkFilesystem) {
		t.Fatalf("err = %v, want ErrNetworkFilesystem", err)
	}
}

func TestTempDirIsLocalFilesystem(t *testing.T) {
	fsType, network, err := filesystemType(t.TempDir())
	if err != nil {
		t.Fatalf("filesystem type: %v", err)
	}
	if network {
		t.Fatalf("temp dir reported as network filesystem %q", fsType)
	}
}
