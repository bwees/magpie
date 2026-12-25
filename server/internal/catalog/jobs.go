package catalog

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/settings"
	requestsapi "magpie/internal/requests/api"

	"github.com/bwees/gusset"
)

const (
	// attempts are for database errors. A TMDB error in addTitle and matchFound has its own waits.
	attempts = 5
	// titleTimeout is enough for a long series: TMDB needs one call for each season.
	titleTimeout = 10 * time.Minute
	// refreshTimeout is enough for a refresh of each Title in a large library.
	refreshTimeout = 6 * time.Hour
	// matchWorkers keeps a scan with thousands of folders from taking all the shared workers.
	matchWorkers = 4
)

// addTitleRetries is the wait before each retry of a TMDB failure while adding a Title. Once they run
// out, TitleAddFailed is published.
var addTitleRetries = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}

// A folder match waits for TMDB as long as it takes: from matchRetryFirst, doubling up to matchRetryMost.
const (
	matchRetryFirst  = settings.Duration(30 * time.Second)
	matchRetryMost   = settings.Duration(time.Hour)
	matchRetryFactor = 2
)

// AddTitle fetches a requested Title from TMDB and adds it.
type AddTitle struct {
	Request requestsapi.RequestApproved `json:"request"`
	// Retry is the position in addTitleRetries of the wait after the next TMDB failure.
	Retry int `json:"retry"`
}

// MatchFolder matches a folder that a library scan found.
type MatchFolder struct {
	Found libraryapi.FolderFound `json:"found"`
	// Wait is how long to wait before retrying if TMDB fails again.
	Wait settings.Duration `json:"wait"`
}

// RefreshTitle reads one Title from TMDB again.
type RefreshTitle struct {
	Title domain.TitleID `json:"title"`
}

// RemoveTitle removes a Title whose last owner removed it from their library.
type RemoveTitle struct {
	Title domain.TitleID `json:"title"`
}

// addTitle retries TMDB failures on its own schedule and then reports them; a Title TMDB doesn't know fails
// at once.
func (s *Service) addTitle(ctx context.Context, job AddTitle) error {
	err := s.AddRequestedTitle(ctx, job.Request)
	if err == nil || !isTmdbError(err) {
		return err
	}
	if !errors.Is(err, ErrTmdbNotFound) && job.Retry < len(addTitleRetries) {
		next := AddTitle{Request: job.Request, Retry: job.Retry + 1}
		return s.jobs.Enqueue(ctx, next, gusset.EnqueueOptions{Delay: addTitleRetries[job.Retry]})
	}
	return s.FailRequestedTitle(ctx, job.Request, err)
}

// matchFound retries TMDB failures with a growing wait; the folder stays queued until TMDB answers.
func (s *Service) matchFound(ctx context.Context, job MatchFolder) error {
	err := s.MatchFolder(ctx, job.Found)
	if err == nil || ctx.Err() != nil || errors.Is(err, ErrTmdbNotFound) || !isTmdbError(err) {
		return err
	}
	slog.WarnContext(ctx, "catalog: TMDB failed while matching a library folder; retrying", "folder", job.Found.Path, "retry_in", job.Wait.Std(), "error", err)
	next := MatchFolder{Found: job.Found, Wait: min(job.Wait*matchRetryFactor, matchRetryMost)}
	return s.jobs.Enqueue(ctx, next, gusset.EnqueueOptions{Delay: job.Wait.Std()})
}

func (s *Service) refreshQueued(ctx context.Context, job RefreshTitle) error {
	return s.pauseOnUnauthorized(ctx, s.RefreshTitle(ctx, job.Title))
}

func (s *Service) removeQueued(ctx context.Context, job RemoveTitle) error {
	err := s.RemoveTitle(ctx, job.Title)
	if errors.Is(err, api.ErrNotFound) {
		return nil
	}
	return err
}
