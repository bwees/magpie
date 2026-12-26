package repositories_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

func TestTranscodeJobs(t *testing.T) {
	ctx, d, base := t.Context(), databasetest.Open(t), time.Now().UTC().Truncate(time.Second)
	agents := repositories.NewAgentRepository(d)
	repo := repositories.NewTranscodeRepository(d, agents, settings.NewStore(d))
	put := func(row any) {
		t.Helper()
		if err := d.Write(ctx, func(ctx context.Context) error { return d.Conn(ctx).Create(row).Error }); err != nil {
			t.Fatal(err)
		}
	}
	agent := func(hostname string) domain.AgentID {
		id := domain.NewID[domain.AgentID]()
		put(&models.AgentRow{ID: string(id), Hostname: hostname, ReportedMode: string(domain.TransferDirectRead), LastSeenAt: base, CreatedAt: base})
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
		put(&row)
		return row.ID
	}
	file, other := domain.NewID[domain.MediaFileID](), domain.NewID[domain.MediaFileID]()
	older := job(file, domain.JobStateSwapped, backlog, 0, nil)
	newer := job(file, domain.JobStateQueued, download, 1, nil)
	backlogOld := job(other, domain.JobStateEncoding, backlog, 2, &zeta)
	downloadNew := job(other, domain.JobStateUploading, download, 4, nil)
	downloadOld := job(other, domain.JobStateOffered, download, 3, nil)
	urgent := job(other, domain.JobStateVerifying, whisper, 5, nil)
	job(other, domain.JobStateFailed, whisper, 6, nil)
	is := func(j domain.Job, id domain.JobID) bool { return j.ID == id }

	if _, err := repo.Job(ctx, domain.NewID[domain.JobID]()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown job: err = %v, want ErrNotFound", err)
	}
	if got, err := repo.Job(ctx, urgent); err != nil || got.ID != urgent || got.Kind != domain.JobKindWhisper || got.State != domain.JobStateVerifying || got.MediaFile != other {
		t.Errorf("Job = %+v, %v", got, err)
	}
	if got, err := repo.JobsForMediaFile(ctx, file); err != nil || !slices.EqualFunc(got, []domain.JobID{newer, older}, is) {
		t.Errorf("JobsForMediaFile = %+v, %v, want newest first", got, err)
	}
	if got, err := repo.JobsForMediaFile(ctx, domain.NewID[domain.MediaFileID]()); err != nil || got == nil || len(got) != 0 {
		t.Errorf("JobsForMediaFile of an unknown file = %v, %v, want an empty slice", got, err)
	}
	if got, err := repo.ActiveJobs(ctx); err != nil || !slices.EqualFunc(got, []domain.JobID{urgent, downloadOld, downloadNew, backlogOld}, is) {
		t.Errorf("ActiveJobs = %+v, %v, want them by priority, then age", got, err)
	}
	wantCounts := map[domain.JobState]int{
		domain.JobStateSwapped: 1, domain.JobStateQueued: 1, domain.JobStateEncoding: 1, domain.JobStateUploading: 1,
		domain.JobStateOffered: 1, domain.JobStateVerifying: 1, domain.JobStateFailed: 1,
	}
	if got, err := repo.QueueSummary(ctx); err != nil || !maps.Equal(got.Counts, wantCounts) {
		t.Errorf("QueueSummary = %+v, %v, want %v", got, err, wantCounts)
	}
	got, err := repo.Agents(ctx)
	if err != nil || len(got) != 2 || got[0].ID != alpha || got[1].ID != zeta || !slices.Equal(got[1].Jobs, []domain.JobID{backlogOld}) {
		t.Errorf("Agents = %+v, %v, want alpha, then zeta with its job", got, err)
	}
}

func TestTranscodeExclusionsAndTarget(t *testing.T) {
	ctx, d := t.Context(), databasetest.Open(t)
	store := settings.NewStore(d)
	repo := repositories.NewTranscodeRepository(d, repositories.NewAgentRepository(d), store)
	excluded := domain.NewID[domain.TitleID]()
	policy := repositories.PolicyKey.Default
	policy.TargetCodec, policy.Preset, policy.CapsMbps = domain.TargetAV110, domain.PresetBalanced, map[domain.ResolutionClass]int{
		domain.Resolution2160: 25, domain.Resolution1080: 10, domain.Resolution720: 5, domain.ResolutionSD: 2,
	}
	err := d.Write(ctx, func(ctx context.Context) error {
		if err := repositories.PolicyKey.Set(ctx, store, policy); err != nil {
			return err
		}
		return d.Conn(ctx).Create(&models.ExclusionRow{Scope: domain.ExcludeTitle, Ref: string(excluded)}).Error
	})
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := repo.IsExcluded(ctx, excluded); err != nil || !ok {
		t.Errorf("excluded title = %v, %v", ok, err)
	}
	if ok, err := repo.IsExcluded(ctx, domain.NewID[domain.TitleID]()); err != nil || ok {
		t.Errorf("unknown title = %v, %v", ok, err)
	}
	got, err := repo.Target(ctx)
	if err != nil || got.Codec != policy.TargetCodec || got.Preset != policy.Preset || !maps.Equal(got.CapsMbps, policy.CapsMbps) {
		t.Errorf("Target = %+v, %v, want %+v", got, err, policy)
	}
}
