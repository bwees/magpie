package fakes

import (
	"context"
	"fmt"
	"io/fs"
	"sync"

	"magpie/internal/clients"
	"magpie/internal/utils/scripted"
)

const FileStatStat scripted.Method = "FileStat.Stat"

// FileStat returns whatever infos were set; other paths don't exist.
type FileStat struct {
	scripted.Script

	mu    sync.Mutex
	infos map[string]clients.TranscodeFileInfo
}

var _ clients.FileStat = (*FileStat)(nil)

func NewFileStat() *FileStat {
	return &FileStat{infos: map[string]clients.TranscodeFileInfo{}}
}

func (f *FileStat) Set(path string, info clients.TranscodeFileInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.infos[path] = info
}

func (f *FileStat) Remove(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.infos, path)
}

func (f *FileStat) Stat(path string) (clients.TranscodeFileInfo, error) {
	if err := f.Enter(context.Background(), FileStatStat); err != nil {
		return clients.TranscodeFileInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	info, ok := f.infos[path]
	if !ok {
		return clients.TranscodeFileInfo{}, fmt.Errorf("stat %s: %w", path, fs.ErrNotExist)
	}
	return info, nil
}
