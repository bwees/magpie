package fakes

import (
	"context"
	"sync"

	"magpie/internal/domain"
	"magpie/internal/identity"
	"magpie/internal/platform/scripted"
)

const JellyfinFilterShowOnlyOwnTitles scripted.Method = "JellyfinFilter.ShowOnlyOwnTitles"

// JellyfinFilter remembers which Jellyfin users show only their own titles.
type JellyfinFilter struct {
	scripted.Script

	mu sync.Mutex
	on map[string]domain.UserID
}

var _ identity.JellyfinFilter = (*JellyfinFilter)(nil)

func NewJellyfinFilter() *JellyfinFilter {
	return &JellyfinFilter{on: map[string]domain.UserID{}}
}

func (f *JellyfinFilter) ShowOnlyOwnTitles(ctx context.Context, jellyfinUser string, user domain.UserID, on bool) error {
	if err := f.Enter(ctx, JellyfinFilterShowOnlyOwnTitles); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if on {
		f.on[jellyfinUser] = user
	} else {
		delete(f.on, jellyfinUser)
	}
	return nil
}

// Filtered returns the Magpie user a Jellyfin user is limited to, and whether they are limited.
func (f *JellyfinFilter) Filtered(jellyfinUser string) (domain.UserID, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, ok := f.on[jellyfinUser]
	return user, ok
}
