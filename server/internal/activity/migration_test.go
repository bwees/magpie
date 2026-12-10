package activity

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/platform/db/dbtest"

	"gorm.io/gorm"
)

const (
	stepsMigration = "00005_activity_pipeline_steps.sql"
	gooseDown      = "-- +goose Down"
	updateKeyword  = "UPDATE"
)

// stepsBackfill is the UPDATE statement of the steps migration, so it can run again over rows a test stores.
func stepsBackfill(t *testing.T) string {
	t.Helper()
	raw, err := fs.ReadFile(Migrations().FS, stepsMigration)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(raw), gooseDown)
	start := strings.Index(up, updateKeyword)
	if start < 0 {
		t.Fatal("the steps migration has no UPDATE")
	}
	return up[start:]
}

func TestStepsMigrationFillsStepsFromTheFacets(t *testing.T) {
	d := dbtest.Open(t, Migrations())
	ctx := context.Background()
	subs := `{"State":"SETTLED","Satisfied":["en"],"Missing":["fr"]}`
	transcode := `{"State":"RUNNING","Job":"J1"}`
	rows := []pipelineRow{
		{TitleID: "T1", EpisodeID: "E1", Stage: api.StageDownloading, Download: downloadActive, DownloadID: "D1", File: fileNone},
		{TitleID: "T1", EpisodeID: "E2", Stage: api.StageAvailable, File: filePresent, SubsChip: &subs},
	}
	err := d.Write(ctx, func(tx *gorm.DB) error {
		for i := range rows {
			rows[i].LastEventID, rows[i].UpdatedAt, rows[i].Steps = "0", time.Now().UTC(), "{}"
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec("UPDATE activity_pipeline SET transcode_chip = ? WHERE episode_id = 'E2'", transcode).Error; err != nil {
			return err
		}
		return tx.Exec(stepsBackfill(t)).Error
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := NewRepository(d).Pipeline(ctx, "T1")
	if err != nil {
		t.Fatal(err)
	}
	if steps := got[0].Steps; steps.Download.State != api.StepRunning || steps.Import.State != api.StepNone {
		t.Errorf("downloading row steps = %+v, want download RUNNING and import NONE", steps)
	}
	steps := got[1].Steps
	if steps.Download.State != api.StepNone || steps.Import.State != api.StepDone || steps.Subtitles.State != api.StepFailed {
		t.Errorf("available row steps = %+v, want download unknown, import DONE, subtitles FAILED", steps)
	}
	if steps.Transcode.State != api.StepRunning || steps.Transcode.Job == nil || *steps.Transcode.Job != "J1" {
		t.Errorf("transcode step = %+v, want RUNNING job J1", steps.Transcode)
	}
}
