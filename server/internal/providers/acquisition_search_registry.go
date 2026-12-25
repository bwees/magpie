package providers

import (
	"sync"

	"magpie/internal/domain"
)

// SearchRegistry holds the searches whose results are still cached. Searching adds to it; grabbing
// and the fallback after a rejection read from it.
type SearchRegistry struct {
	mu       sync.Mutex
	searches map[domain.SearchID]*ActiveSearch
}

func NewSearchRegistry() *SearchRegistry {
	return &SearchRegistry{searches: map[domain.SearchID]*ActiveSearch{}}
}

func (r *SearchRegistry) Add(st *ActiveSearch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.searches[st.ID] = st
}

func (r *SearchRegistry) Remove(id domain.SearchID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.searches, id)
}

// Find returns ErrSearchNotFound once a search expired.
func (r *SearchRegistry) Find(id domain.SearchID) (*ActiveSearch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.searches[id]
	if !ok {
		return nil, domain.ErrSearchNotFound
	}
	return st, nil
}

func (r *SearchRegistry) All() []*ActiveSearch {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := make([]*ActiveSearch, 0, len(r.searches))
	for _, st := range r.searches {
		list = append(list, st)
	}
	return list
}
