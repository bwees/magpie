// Package restart stops the application gracefully, and main then starts the same binary again in its place.
package restart

import (
	"sync/atomic"

	"github.com/bwees/gusset"
)

// Request tells main that the application asked for a restart.
type Request struct{ asked atomic.Bool }

func (r *Request) Asked() bool { return r.asked.Load() }

type Restarter struct {
	process *gusset.Process
	request *Request
}

func New(process *gusset.Process, request *Request) *Restarter {
	return &Restarter{process: process, request: request}
}

// Restart asks for a stop. It returns at once, so the response of the request still leaves.
func (r *Restarter) Restart() {
	r.request.asked.Store(true)
	r.process.Stop()
}
