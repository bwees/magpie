package fakes

import (
	"context"
	"slices"
	"sync"

	"magpie/internal/clients"
	"magpie/internal/utils/scripted"
)

const (
	JellyfinLibraryRefreshPath scripted.Method = "JellyfinLibrary.RefreshPath"
	JellyfinLibraryPlayHistory scripted.Method = "JellyfinLibrary.PlayHistory"
)

// JellyfinLibrary records refreshes and serves the play history set with SetPlays.
type JellyfinLibrary struct {
	scripted.Script

	mu        sync.Mutex
	refreshed []string
	plays     []clients.PlayRecord
}

func (j *JellyfinLibrary) SetPlays(plays []clients.PlayRecord) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.plays = slices.Clone(plays)
}

func (j *JellyfinLibrary) PlayHistory(ctx context.Context) ([]clients.PlayRecord, error) {
	if err := j.Enter(ctx, JellyfinLibraryPlayHistory); err != nil {
		return nil, err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.plays), nil
}

var _ clients.JellyfinLibrary = (*JellyfinLibrary)(nil)

func NewJellyfinLibrary() *JellyfinLibrary {
	return &JellyfinLibrary{}
}

// Refreshed returns every path passed to RefreshPath, in call order.
func (j *JellyfinLibrary) Refreshed() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.refreshed)
}

func (j *JellyfinLibrary) RefreshPath(ctx context.Context, path string) error {
	if err := j.Enter(ctx, JellyfinLibraryRefreshPath); err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.refreshed = append(j.refreshed, path)
	return nil
}
