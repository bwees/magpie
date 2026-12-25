package activity

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"
	transcodeapi "magpie/internal/transcode/api"
)

// RepairPipeline frees rows waiting for an event that will never come: a download that left qBittorrent,
// or a transcode job no agent holds. Releases before the fix for both left such rows behind.
type RepairPipeline struct{}

// owners is what Acquisition and Transcode say about the downloads and jobs rows wait on.
type owners struct {
	live []domain.DownloadID
	// jobs holds nil for a job Transcode doesn't know.
	jobs map[domain.JobID]*transcodeapi.Job
}

// repairPipeline checks each waiting row against its owner. All of it is in one transaction, so no event can change
// a row in between.
func (s *Service) repairPipeline(ctx context.Context, _ RepairPipeline) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		rows, err := s.repo.unsettledRows(ctx)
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

func (s *Service) rowOwners(ctx context.Context, rows []pipelineRow) (owners, error) {
	active, err := s.acquisition.ActiveDownloads(ctx)
	if err != nil {
		return owners{}, err
	}
	o := owners{jobs: map[domain.JobID]*transcodeapi.Job{}}
	for _, d := range active {
		o.live = append(o.live, d.ID)
	}
	for _, row := range rows {
		f, err := row.facets()
		if err != nil {
			return owners{}, err
		}
		if !running(f) {
			continue
		}
		id := *f.Steps.Transcode.Job
		job, err := s.transcode.Job(ctx, id)
		switch {
		case errors.Is(err, transcodeapi.ErrNotFound):
			o.jobs[id] = nil
		case err != nil:
			return owners{}, err
		default:
			o.jobs[id] = &job
		}
	}
	return o, nil
}

func (s *Service) repairRow(ctx context.Context, row pipelineRow, o owners) (bool, error) {
	f, err := row.facets()
	if err != nil {
		return false, err
	}
	f, repaired := o.settle(f, s.clock.Now().UTC())
	if !repaired {
		return false, nil
	}
	if err := row.setFacets(f); err != nil {
		return false, err
	}
	return true, s.repo.savePipelineRow(ctx, &row)
}

// settle drops from f what its owners say has ended, and reports whether anything had.
func (o owners) settle(f facets, now time.Time) (facets, bool) {
	settled := false
	if f.Download == downloadActive && !slices.Contains(o.live, f.DownloadID) {
		f.Download, settled = downloadIdle, true
		if f.Steps.Download.State == api.StepRunning {
			f.Steps.Download = stepRecord{}
		}
	}
	if running(f) {
		if step, ended := stepAfter(o.jobs[*f.Steps.Transcode.Job], now); ended {
			f.Steps.Transcode, settled = step, true
		}
	}
	return f, settled
}

func running(f facets) bool {
	return f.Steps.Transcode.State == api.StepRunning && f.Steps.Transcode.Job != nil
}

// stepAfter is the transcode step a RUNNING step becomes once no agent holds its job. A job Transcode
// doesn't know or cancelled leaves no step. Any other job keeps the step; its own events move it.
func stepAfter(job *transcodeapi.Job, now time.Time) (stepRecord, bool) {
	switch {
	case job == nil || job.State == transcodeapi.StateCancelled:
		return stepRecord{}, true
	case job.State == transcodeapi.StateQueued || job.State == transcodeapi.StateOffered:
		return reached(api.StepQueued, now, ""), true
	}
	return stepRecord{}, false
}
