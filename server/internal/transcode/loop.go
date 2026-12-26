package transcode

import (
	"context"
	"log/slog"
	"time"

	"github.com/bwees/gusset"
)

// Loop looks for silent agents and offers jobs while the server runs.
type Loop struct {
	agents *AgentService
	jobs   *JobService
	wake   *Wake
	every  time.Duration
}

func NewLoop(agents *AgentService, jobs *JobService, wake *Wake, timings Timings) *Loop {
	return &Loop{agents: agents, jobs: jobs, wake: wake, every: timings.SweepEvery}
}

// RegisterHandlers runs the loop in each process, because the process with the agent sockets must run it.
func (l *Loop) RegisterHandlers(h *gusset.Handlers) {
	h.Run(l.run, gusset.RunOptions{EachProcess: true})
}

func (l *Loop) run(ctx context.Context) error {
	if err := l.jobs.SweepStaging(ctx); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "transcode: sweeping staged files failed", "error", err)
	}
	ticker := time.NewTicker(l.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := l.agents.Sweep(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "transcode: agent sweep failed", "error", err)
			}
		case <-l.wake.C():
		}
		if err := l.jobs.Schedule(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "transcode: scheduling failed", "error", err)
		}
	}
}
