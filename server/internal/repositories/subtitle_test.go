package repositories_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
)

func TestSubtitleState(t *testing.T) {
	const english, spanish, japanese domain.Language = "en", "es", "ja"
	ctx, d, file, now := t.Context(), databasetest.Open(t), domain.NewID[domain.MediaFileID](), time.Now()
	repo := repositories.NewSubtitleRepository(d)
	err := d.Write(ctx, func(ctx context.Context) error {
		if err := repo.InsertFile(ctx, models.FileRow{MediaFileID: file, TitleID: domain.NewID[domain.TitleID](), ImportedAt: now}); err != nil {
			return err
		}
		err := repo.InsertSubtitles(ctx,
			models.SubtitleRow{ID: "1", MediaFileID: file, Language: spanish, AddedAt: now},
			models.SubtitleRow{ID: "2", MediaFileID: file, Language: english, Forced: true, AddedAt: now},
			models.SubtitleRow{ID: "3", MediaFileID: file, Language: english, SDH: true, AddedAt: now},
			models.SubtitleRow{ID: "4", MediaFileID: file, Language: english, AddedAt: now},
		)
		if err != nil {
			return err
		}
		return repo.SaveWanted(ctx,
			models.WantedRow{MediaFileID: file, Language: japanese, Position: 2, CreatedAt: now},
			models.WantedRow{MediaFileID: file, Language: spanish, Position: 0, CreatedAt: now},
			models.WantedRow{MediaFileID: file, Language: english, Position: 1, CreatedAt: now},
		)
	})
	if err != nil {
		t.Fatal(err)
	}

	st, known, err := repo.State(ctx, file)
	if err != nil || !known {
		t.Fatalf("State = %v, %v, want a known file", known, err)
	}
	if !slices.EqualFunc(st.Subtitles, []domain.SubtitleID{"4", "3", "2", "1"}, func(s models.SubtitleRow, id domain.SubtitleID) bool { return s.ID == id }) {
		t.Errorf("subtitles = %+v, want them by language, then forced, then SDH", st.Subtitles)
	}
	if !slices.EqualFunc(st.Wanted, []domain.Language{spanish, english, japanese}, func(w models.WantedRow, l domain.Language) bool { return w.Language == l }) {
		t.Errorf("wanted = %+v, want them by position", st.Wanted)
	}
	if _, known, err := repo.State(ctx, domain.NewID[domain.MediaFileID]()); err != nil || known {
		t.Errorf("State of an unknown file = %v, %v", known, err)
	}
}
