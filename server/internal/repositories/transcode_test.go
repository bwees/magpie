package repositories_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

func TestTranscodeJobs(t *testing.T) {
	ctx, d, base := t.Context(), databasetest.Open(t), time.Now().UTC().Truncate(time.Second)
	agents := repositories.NewAgentRepository(d)
	repo := repositories.NewTranscodeRepository(d, agents)
	write := func(fn func(ctx context.Context) error) {
		t.Helper()
		if err := d.Write(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	agent := func(hostname string) domain.AgentID {
		id := domain.NewID[domain.AgentID]()
		row := models.AgentRow{ID: string(id), Hostname: hostname, ReportedMode: string(domain.TransferDirectRead), LastSeenAt: base, CreatedAt: base}
		write(func(ctx context.Context) error { return database.Tables(ctx, d).Agents.Insert(ctx, &row) })
		return id
	}
	zeta, alpha := agent("zeta"), agent("alpha")
	const backlog, download, whisper = 0, 1, 2
	job := func(file domain.MediaFileID, state domain.JobState, priority, minute int, holder *domain.AgentID) domain.JobID {
		queued := base.Add(time.Duration(minute) * time.Minute)
		row := models.JobRow{
			ID: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFileID: file, TitleID: domain.NewID[domain.TitleID](),
			Origin: domain.OriginDownload, State: state, Priority: priority, Attempt: 1, AgentID: holder, ExcludedAgents: "[]",
			QueuedAt: queued, UpdatedAt: queued,
		}
		if priority == whisper {
			row.Kind = domain.JobKindWhisper
		}
		write(func(ctx context.Context) error { return repo.InsertJob(ctx, row) })
		return row.ID
	}
	file, other := domain.NewID[domain.MediaFileID](), domain.NewID[domain.MediaFileID]()
	older := job(file, domain.JobStateSwapped, backlog, 0, nil)
	newer := job(file, domain.JobStateQueued, download, 1, nil)
	backlogOld := job(other, domain.JobStateEncoding, backlog, 2, &zeta)
	downloadNew := job(other, domain.JobStateUploading, download, 4, nil)
	downloadOld := job(other, domain.JobStateOffered, download, 3, nil)
	urgent := job(other, domain.JobStateVerifying, whisper, 5, nil)
	failed := job(other, domain.JobStateFailed, whisper, 6, nil)

	if _, err := repo.Job(ctx, domain.NewID[domain.JobID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown job: err = %v, want ErrNotFound", err)
	}
	if got, err := repo.Job(ctx, urgent); err != nil || got.ID != urgent || got.Kind != domain.JobKindWhisper || got.State != domain.JobStateVerifying || got.MediaFile != other {
		t.Errorf("Job = %+v, %v", got, err)
	}
	wantOrder := []domain.JobID{urgent, downloadOld, downloadNew, backlogOld, newer, failed, older}
	list, err := repo.List(ctx, repositories.JobFilter{Limit: len(wantOrder)})
	if err != nil || !slices.EqualFunc(list, wantOrder, func(row models.JobRow, id domain.JobID) bool { return row.ID == id }) {
		t.Errorf("List = %+v, %v, want the active jobs by priority, then age, then the queued one, then the newest first", list, err)
	}
	wantCounts := map[domain.JobState]int{
		domain.JobStateSwapped: 1, domain.JobStateQueued: 1, domain.JobStateEncoding: 1, domain.JobStateUploading: 1,
		domain.JobStateOffered: 1, domain.JobStateVerifying: 1, domain.JobStateFailed: 1,
	}
	if got, err := repo.Counts(ctx); err != nil || !maps.Equal(got, wantCounts) {
		t.Errorf("Counts = %+v, %v, want %v", got, err, wantCounts)
	}
	got, err := repo.Agents(ctx)
	if err != nil || len(got) != 2 || got[0].ID != alpha || got[1].ID != zeta || !slices.Equal(got[1].Jobs, []domain.JobID{backlogOld}) {
		t.Errorf("Agents = %+v, %v, want alpha, then zeta with its job", got, err)
	}
}

func TestTranscodeExclusions(t *testing.T) {
	ctx, d := t.Context(), databasetest.Open(t)
	repo := repositories.NewTranscodeRepository(d, repositories.NewAgentRepository(d))
	const folder, otherFolder = "/movies", "/series"
	title, otherTitle := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	err := d.Write(ctx, func(ctx context.Context) error {
		if err := repo.SaveExclusion(ctx, models.ExclusionRow{Scope: domain.ExcludeTitle, Ref: string(title)}); err != nil {
			return err
		}
		return repo.SaveExclusion(ctx, models.ExclusionRow{Scope: domain.ExcludeRootFolder, Ref: folder})
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		title  domain.TitleID
		folder string
		want   bool
	}{{title, otherFolder, true}, {otherTitle, folder + "/", true}, {otherTitle, otherFolder, false}} {
		if got, err := repo.IsExcluded(ctx, c.title, c.folder); err != nil || got != c.want {
			t.Errorf("IsExcluded(%s, %s) = %v, %v, want %v", c.title, c.folder, got, err, c.want)
		}
	}
}
