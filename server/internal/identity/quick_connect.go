package identity

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/bwees/gusset"
)

// maxPendingQuickConnects bounds the in-memory handles anonymous callers can create.
const maxPendingQuickConnects = 1000

type pendingQuickConnect struct {
	secret    string
	expiresAt time.Time
}

// quickConnects maps the opaque handles given to browsers to Jellyfin's Quick Connect secrets,
// so the secret never leaves the server. Pending sign-ins are lost on restart.
type quickConnects struct {
	mu      sync.Mutex
	clock   *gusset.Clock
	pending map[string]pendingQuickConnect
}

func newQuickConnects(clock *gusset.Clock) *quickConnects {
	return &quickConnects{clock: clock, pending: map[string]pendingQuickConnect{}}
}

func (q *quickConnects) add(secret string, expiresAt time.Time) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dropExpired()
	if len(q.pending) >= maxPendingQuickConnects {
		return "", ErrTooManySignIns
	}
	handle := rand.Text()
	q.pending[handle] = pendingQuickConnect{secret: secret, expiresAt: expiresAt}
	return handle, nil
}

// secret returns the secret behind a live handle.
func (q *quickConnects) secret(handle string) (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dropExpired()
	p, ok := q.pending[handle]
	return p.secret, ok
}

func (q *quickConnects) remove(handle string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.pending, handle)
}

func (q *quickConnects) dropExpired() {
	now := q.clock.Now()
	for handle, p := range q.pending {
		if !now.Before(p.expiresAt) {
			delete(q.pending, handle)
		}
	}
}
