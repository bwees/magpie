package workflows

import (
	"context"
	"log/slog"
	"time"

	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset"
)

// TranscodeLoop looks for silent agents and offers jobs while the server runs.
type TranscodeLoop struct {
	agents *services.AgentService
	jobs   *services.TranscodeService
	wake   *providers.Wake
	every  time.Duration
}

func NewTranscodeLoop(agents *services.AgentService, jobs *services.TranscodeService, wake *providers.Wake, timings services.Timings) *TranscodeLoop {
	return &TranscodeLoop{agents: agents, jobs: jobs, wake: wake, every: timings.SweepEvery}
}

// RegisterHandlers runs the loop in each process, because the process with the agent sockets must run it.
func (l *TranscodeLoop) RegisterHandlers(h *gusset.Handlers) {
	h.Run(l.run, gusset.RunOptions{EachProcess: true})
}

func (l *TranscodeLoop) run(ctx context.Context) error {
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
