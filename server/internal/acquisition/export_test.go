package acquisition

import (
	"slices"
)

var InsideSavePath = insideSavePath

// Settling says if a search still waits for its automatic grab.
func (r *SearchRegistry) Settling() bool {
	return slices.ContainsFunc(r.all(), func(st *search) bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.grabPending()
	})
}

// ForgetProgress leaves the service with nothing in memory, as a restart does.
func (s *DownloadService) ForgetProgress() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.live)
	clear(s.marks)
	clear(s.savedMarks)
}
