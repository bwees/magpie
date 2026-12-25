package repositories_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
)

func TestSubtitlesAndCoverageOfAFile(t *testing.T) {
	const english, spanish, japanese domain.Language = "en", "es", "ja"
	ctx, d, file, now := t.Context(), databasetest.Open(t), domain.NewID[domain.MediaFileID](), time.Now()
	repo := repositories.NewSubtitleRepository(d)
	points, best, percent := 166, 180, 92
	provider, embedded := domain.SourceProvider, domain.SourceEmbedded
	subtitles := []models.SubtitleRow{
		{ID: "1", Language: spanish, Source: provider, Score: &points, MaxScore: &best, Synced: true, Path: "/m/Film.es.srt"},
		{ID: "2", Language: english, Forced: true, Source: domain.SourceRelease, Path: "/m/Film.en.forced.srt"},
		{ID: "3", Language: english, SDH: true, Source: provider, Path: "/m/Film.en.sdh.srt"},
		{ID: "4", Language: english, Source: embedded},
	}
	wanted := []models.WantedRow{
		{Language: spanish, Position: 0, Status: domain.WantedStatusSatisfied, Source: &provider},
		{Language: english, Position: 1, Status: domain.WantedStatusSatisfied, Source: &embedded},
		{Language: japanese, Position: 2, Status: domain.WantedStatusMissing},
	}
	err := d.Write(ctx, func(ctx context.Context) error {
		tx := d.Conn(ctx)
		if err := repositories.InsertFile(tx, models.FileRow{MediaFileID: file, TitleID: domain.NewID[domain.TitleID](), ImportedAt: now}); err != nil {
			return err
		}
		for _, row := range subtitles {
			row.MediaFileID, row.AddedAt = file, now
			if err := repositories.SaveSubtitle(tx, row); err != nil {
				return err
			}
		}
		for i := range wanted {
			wanted[i].MediaFileID, wanted[i].Priority, wanted[i].CreatedAt = file, domain.PriorityImport, now
		}
		return repositories.SaveWanted(tx, wanted)
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := repo.ForFile(ctx, file)
	want := []domain.Subtitle{
		{Language: english, Source: embedded},
		{Language: english, SDH: true, Source: provider, Path: "/m/Film.en.sdh.srt"},
		{Language: english, Forced: true, Source: domain.SourceRelease, Path: "/m/Film.en.forced.srt"},
		{Language: spanish, Source: provider, Score: &percent, Synced: true, Path: "/m/Film.es.srt"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ForFile = %+v, %v, want them by language, then forced, then SDH: %+v", got, err, want)
	}
	coverage, err := repo.Coverage(ctx, file)
	wantCoverage := []domain.LanguageCoverage{
		{Language: spanish, Status: domain.CoverageSatisfied, Source: &provider},
		{Language: english, Status: domain.CoverageSatisfied, Source: &embedded},
		{Language: japanese, Status: domain.CoverageMissing},
	}
	if err != nil || !reflect.DeepEqual(coverage, wantCoverage) {
		t.Errorf("Coverage = %+v, %v, want the wanted order %+v", coverage, err, wantCoverage)
	}

	unknown := domain.NewID[domain.MediaFileID]()
	if subs, err := repo.ForFile(ctx, unknown); err != nil || subs == nil || len(subs) != 0 {
		t.Errorf("ForFile of an unknown file = %v, %v, want an empty slice", subs, err)
	}
	if cov, err := repo.Coverage(ctx, unknown); err != nil || cov == nil || len(cov) != 0 {
		t.Errorf("Coverage of an unknown file = %v, %v, want an empty slice", cov, err)
	}
}

func TestSubtitleQuota(t *testing.T) {
	ctx, d := t.Context(), databasetest.Open(t)
	remaining, resetAt := 17, time.Now().Add(3*time.Hour).UTC().Truncate(time.Second)
	err := d.Write(ctx, func(ctx context.Context) error {
		return repositories.SubtitleSaveSession(d.Conn(ctx), models.SubtitleSessionRow{DownloadsRemaining: &remaining, ResetAt: &resetAt})
	})
	if err != nil {
		t.Fatal(err)
	}

	quota, err := repositories.NewSubtitleRepository(d).Quota(ctx)
	if err != nil || quota.Remaining != remaining || !quota.ResetAt.Equal(resetAt) {
		t.Errorf("Quota = %+v, %v, want %d until %v", quota, err, remaining, resetAt)
	}
}
