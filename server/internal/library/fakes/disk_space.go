package fakes

import (
	"io/fs"
	"sync"

	"magpie/internal/library"
)

// DiskSpace reports the usage set for each path; other paths don't exist.
type DiskSpace struct {
	mu    sync.Mutex
	usage map[string]library.DiskUsage
}

var _ library.DiskSpace = (*DiskSpace)(nil)

func NewDiskSpace() *DiskSpace {
	return &DiskSpace{usage: map[string]library.DiskUsage{}}
}

func (d *DiskSpace) Set(path string, usage library.DiskUsage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.usage[path] = usage
}

func (d *DiskSpace) Usage(path string) (library.DiskUsage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	usage, ok := d.usage[path]
	if !ok {
		return library.DiskUsage{}, &fs.PathError{Op: "statfs", Path: path, Err: fs.ErrNotExist}
	}
	return usage, nil
}
