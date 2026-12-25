package library

import (
	"context"
	"errors"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/settings"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
	"gorm.io/gorm"
)

const (
	diskAttempts = 5
	// A failed scan shows in its status and the admin starts another, so it isn't retried.
	scanAttempts = 1

	// importTimeout is for the copy of a season pack to a slow disk.
	importTimeout = 12 * time.Hour
	// swapTimeout is for the hash of one large file.
	swapTimeout = 2 * time.Hour
	// linkTimeout is for the probes of all episodes of a series.
	linkTimeout = 6 * time.Hour
	// metadataTimeout is for work that opens no large file: a rename, a delete or a stat of many files.
	metadataTimeout = time.Hour

	// linkWorkers keeps the probes of a large scan away from the shared workers.
	linkWorkers = 4
)

// importRetries are the waits before each retry of an import that hit a file error. Once they run out,
// the import fails and ImportFailed is published.
var importRetries = []settings.Duration{
	settings.Duration(30 * time.Second), settings.Duration(2 * time.Minute), settings.Duration(10 * time.Minute),
}

type (
	// ImportDownload imports one download. The imports row says whether it ran.
	ImportDownload struct {
		Download domain.DownloadID `json:"download"`
		// Retries are the waits left before giving up.
		Retries []settings.Duration `json:"retries"`
	}
	// SwapTranscode swaps one verified transcode into the library.
	SwapTranscode struct {
		Verified transcodeapi.TranscodeVerified `json:"verified"`
	}
	ScanLibrary struct{}
	// LinkScanFolder links one matched scan folder. The status of the scan folder says whether it ran.
	LinkScanFolder struct {
		Folder string `json:"folder"`
	}
	RenameEpisodes struct {
		Change catalogapi.EpisodeGroupChanged `json:"change"`
	}
	// RemoveTitleFiles drops a removed title's files, deleting them from disk when DeleteFiles is set.
	RemoveTitleFiles struct {
		Title       domain.TitleID `json:"title"`
		DeleteFiles bool           `json:"deleteFiles"`
	}
	// RestampETags stamps the files that have no ETag; the empty column says which still need it.
	RestampETags struct{}
)

// OrderKey keeps the renumberings of one series in their order, because each one starts from the numbers that
// the last one gave.
func (j RenameEpisodes) OrderKey() string { return "library.rename:" + string(j.Change.Title) }

func newImport(id domain.DownloadID) ImportDownload {
	return ImportDownload{Download: id, Retries: importRetries}
}

// runImport imports a download. A problem the user must solve fails it at once. A file error is retried on the
// job's schedule, then fails it. After a shutdown, gusset runs the job again.
func (s *Service) runImport(ctx context.Context, job ImportDownload) error {
	err := s.importDownload(ctx, job.Download)
	if err == nil || errors.Is(ctx.Err(), context.Canceled) {
		return err
	}
	// An import that used all its time must still record its failure.
	ctx = context.WithoutCancel(ctx)
	var problem *importProblem
	switch {
	case errors.As(err, &problem):
		return s.failImport(ctx, job.Download, problem)
	case len(job.Retries) > 0:
		return s.retryLater(ctx, job, err)
	}
	return s.failImport(ctx, job.Download, failed(err.Error(), nil))
}

// retryLater records a failed attempt and books the next one.
func (s *Service) retryLater(ctx context.Context, job ImportDownload, cause error) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		_, err := moveImport(s.db.Conn(ctx), job.Download, []ImportStatus{ImportPending}, map[string]any{
			"last_error": cause.Error(), "attempts": gorm.Expr("attempts + 1"), "updated_at": s.clock.Now().UTC(),
		})
		if err != nil {
			return err
		}
		next := ImportDownload{Download: job.Download, Retries: job.Retries[1:]}
		return s.jobs.Enqueue(ctx, next, gusset.EnqueueOptions{Delay: job.Retries[0].Std()})
	})
}
