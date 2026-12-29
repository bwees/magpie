package fakes

import (
	"context"
	"path/filepath"
	"sync"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
)

const MediaProberProbe scripted.Method = "MediaProber.Probe"

// MediaProber returns the media info set for each path. Unknown paths fail with ErrProbeFailed.
type MediaProber struct {
	scripted.Script

	mu    sync.RWMutex
	infos map[string]domain.MediaInfo
}

var _ clients.MediaProber = (*MediaProber)(nil)

func NewMediaProber() *MediaProber {
	return &MediaProber{infos: map[string]domain.MediaInfo{}}
}

func (p *MediaProber) Set(path string, info domain.MediaInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.infos[filepath.Clean(path)] = info
}

func (p *MediaProber) Probe(ctx context.Context, path string) (domain.MediaInfo, error) {
	if err := p.Enter(ctx, MediaProberProbe); err != nil {
		return domain.MediaInfo{}, err
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	info, ok := p.infos[filepath.Clean(path)]
	if !ok {
		return domain.MediaInfo{}, clients.ErrProbeFailed
	}
	return info, nil
}
