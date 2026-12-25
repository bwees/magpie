package subtitles

import (
	"context"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/db"
	"magpie/internal/subtitles/api"
	"magpie/internal/subtitles/api/contracttest"
)

// Search runs a search without its job, so that a test can cancel it.
func (s *Service) Search(ctx context.Context, file domain.MediaFileID) error {
	return s.searchFile(ctx, SearchFile{MediaFile: file, Priority: PriorityImport})
}

// SeedQuota stores what OpenSubtitles last said about the daily quota.
func SeedQuota(ctx context.Context, d *db.DB, remaining int, resetAt time.Time) error {
	return d.Write(ctx, func(ctx context.Context) error {
		return saveSession(d.Conn(ctx), sessionRow{DownloadsRemaining: &remaining, ResetAt: &resetAt})
	})
}

// SeedReader stores a contract-suite fixture. Scores are stored as percent of 100.
func SeedReader(ctx context.Context, d *db.DB, f contracttest.Fixture) error {
	return d.Write(ctx, func(ctx context.Context) error {
		for id, file := range f.Files {
			if err := insertFile(d.Conn(ctx), fileRow{MediaFileID: id, TitleID: domain.NewID[domain.TitleID](), Settled: true, ImportedAt: time.Now()}); err != nil {
				return err
			}
			for _, sub := range file.Subtitles {
				row := subtitleRow{
					ID: newSubtitleID(), MediaFileID: id, Language: sub.Language, Forced: sub.Forced, SDH: sub.SDH,
					Source: sub.Source, Synced: sub.Synced, Path: sub.Path, AddedAt: time.Now(),
				}
				if sub.Score != nil {
					points, max := *sub.Score, percent
					row.Score, row.MaxScore = &points, &max
				}
				if err := saveSubtitle(d.Conn(ctx), row); err != nil {
					return err
				}
			}
			for position, cov := range file.Coverage {
				row := wantedRow{
					MediaFileID: id, Language: cov.Language, Forced: cov.Forced, Position: position,
					Status: statusFor(cov.Status), Source: cov.Source, Priority: PriorityImport, CreatedAt: time.Now(),
				}
				if err := saveWanted(d.Conn(ctx), []wantedRow{row}); err != nil {
					return err
				}
			}
		}
		return saveSession(d.Conn(ctx), sessionRow{DownloadsRemaining: &f.Quota.Remaining, ResetAt: &f.Quota.ResetAt})
	})
}

func statusFor(c api.CoverageStatus) WantedStatus {
	switch c {
	case api.CoverageSatisfied:
		return StatusSatisfied
	case api.CoverageMissing:
		return StatusMissing
	default:
		return StatusPending
	}
}
