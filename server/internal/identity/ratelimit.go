package identity

import (
	"sync"
	"time"

	"github.com/bwees/gusset"
)

const (
	// MaxFailedSignIns failures from one IP inside SignInWindow block that IP's next sign-in.
	MaxFailedSignIns = 10
	SignInWindow     = 10 * time.Minute
)

// signInLimiter keeps the times of recent failed sign-ins per client IP. secret.Attempts does not fit: it counts
// each sign-in, and its Forget after a correct one lets a user of Jellyfin guess the password of the admin.
type signInLimiter struct {
	mu       sync.Mutex
	clock    *gusset.Clock
	failures map[string][]time.Time
}

func newSignInLimiter(clock *gusset.Clock) *signInLimiter {
	return &signInLimiter{clock: clock, failures: map[string][]time.Time{}}
}

func (l *signInLimiter) Allowed(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(ip)) < MaxFailedSignIns
}

func (l *signInLimiter) Failed(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.recent(ip), l.clock.Now())
}

// recent drops failures older than the window and forgets IPs with none left.
func (l *signInLimiter) recent(ip string) []time.Time {
	cutoff := l.clock.Now().Add(-SignInWindow)
	kept := l.failures[ip][:0]
	for _, at := range l.failures[ip] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, ip)
		return nil
	}
	l.failures[ip] = kept
	return kept
}
