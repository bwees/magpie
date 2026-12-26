package fakes

import (
	"io/fs"
	"sync"

	"magpie/internal/clients"
)

// DiskSpace reports the usage set for each path; other paths don't exist.
type DiskSpace struct {
	mu    sync.Mutex
	usage map[string]clients.DiskUsage
}

var _ clients.DiskSpace = (*DiskSpace)(nil)

func NewDiskSpace() *DiskSpace {
	return &DiskSpace{usage: map[string]clients.DiskUsage{}}
}

func (d *DiskSpace) Set(path string, usage clients.DiskUsage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.usage[path] = usage
}

func (d *DiskSpace) Usage(path string) (clients.DiskUsage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	usage, ok := d.usage[path]
	if !ok {
		return clients.DiskUsage{}, &fs.PathError{Op: "statfs", Path: path, Err: fs.ErrNotExist}
	}
	return usage, nil
}
