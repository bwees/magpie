package domain

import (
	"slices"
	"strings"
)

// Key is (title, episodes, trigger): a search with the same key that is still queued isn't queued again.
func (r SearchRequest) Key() string {
	episodes := make([]string, 0, len(r.Episodes))
	for _, ep := range r.Episodes {
		episodes = append(episodes, string(ep))
	}
	slices.Sort(episodes)
	return strings.Join([]string{string(r.Title), strings.Join(episodes, ","), string(r.Trigger)}, "|")
}
