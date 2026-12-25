package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

// RepairPipeline frees rows waiting for an event that will never come: a download that left qBittorrent,
// or a transcode job no agent holds. Releases before the fix for both left such rows behind.
type RepairPipeline struct{}

// owners is what Acquisition and Transcode say about the downloads and jobs rows wait on.
type owners struct {
	live []domain.DownloadID
	// jobs holds nil for a job Transcode doesn't know.
	jobs map[domain.JobID]*domain.Job
}

// repairPipeline checks each waiting row against its owner. All of it is in one transaction, so no event can change
// a row in between.
func (s *ActivityService) repairPipeline(ctx context.Context, _ RepairPipeline) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		rows, err := s.activity.UnsettledRows(ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		o, err := s.rowOwners(ctx, rows)
		if err != nil {
			return err
		}
		var touched []domain.TitleID
		for _, row := range rows {
			repaired, err := s.repairRow(ctx, row, o)
			if err != nil {
				return err
			}
			if title := domain.TitleID(row.TitleID); repaired && !slices.Contains(touched, title) {
				touched = append(touched, title)
			}
		}
		for _, title := range touched {
			if err := s.pipelineChanged(ctx, s.newEvent(nil), title); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *ActivityService) rowOwners(ctx context.Context, rows []models.PipelineRow) (owners, error) {
	active, err := s.acquisition.ActiveDownloads(ctx)
	if err != nil {
		return owners{}, err
	}
	o := owners{jobs: map[domain.JobID]*domain.Job{}}
	for _, d := range active {
		o.live = append(o.live, d.ID)
	}
	for _, row := range rows {
		f, err := row.Facets()
		if err != nil {
			return owners{}, err
		}
		if !running(f) {
			continue
		}
		id := *f.Steps.Transcode.Job
		job, err := s.transcodes.Job(ctx, id)
		switch {
		case errors.Is(err, apperr.ErrNotFound):
			o.jobs[id] = nil
		case err != nil:
			return owners{}, err
		default:
			o.jobs[id] = &job
		}
	}
	return o, nil
}

func (s *ActivityService) repairRow(ctx context.Context, row models.PipelineRow, o owners) (bool, error) {
	f, err := row.Facets()
	if err != nil {
		return false, err
	}
	f, repaired := o.settle(f, s.clock.Now().UTC())
	if !repaired {
		return false, nil
	}
	if err := row.SetFacets(f); err != nil {
		return false, err
	}
	return true, s.activity.SavePipelineRow(ctx, &row)
}

// settle drops from f what its owners say has ended, and reports whether anything had.
func (o owners) settle(f domain.PipelineFacets, now time.Time) (domain.PipelineFacets, bool) {
	settled := false
	if f.Download == domain.DownloadActive && !slices.Contains(o.live, f.DownloadID) {
		f.Download, settled = domain.DownloadIdle, true
		if f.Steps.Download.State == domain.StepRunning {
			f.Steps.Download = domain.StepRecord{}
		}
	}
	if running(f) {
		if step, ended := stepAfter(o.jobs[*f.Steps.Transcode.Job], now); ended {
			f.Steps.Transcode, settled = step, true
		}
	}
	return f, settled
}

func running(f domain.PipelineFacets) bool {
	return f.Steps.Transcode.State == domain.StepRunning && f.Steps.Transcode.Job != nil
}

// stepAfter is the transcode step a RUNNING step becomes once no agent holds its job. A job Transcode
// doesn't know or cancelled leaves no step. Any other job keeps the step; its own events move it.
func stepAfter(job *domain.Job, now time.Time) (domain.StepRecord, bool) {
	switch {
	case job == nil || job.State == domain.JobStateCancelled:
		return domain.StepRecord{}, true
	case job.State == domain.JobStateQueued || job.State == domain.JobStateOffered:
		return reached(domain.StepQueued, now, ""), true
	}
	return domain.StepRecord{}, false
}
