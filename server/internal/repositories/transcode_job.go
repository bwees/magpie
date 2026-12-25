package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AgentHeld are the states in which an agent holds the job and must heartbeat it.
var AgentHeld = []domain.JobState{domain.JobStateLeased, domain.JobStateFetching, domain.JobStateEncoding, domain.JobStateChecking, domain.JobStateUploading}

// SlotStates are the states that take a device slot: offered or held by an agent.
var SlotStates = append([]domain.JobState{domain.JobStateOffered}, AgentHeld...)

func activeStates() []domain.JobState {
	return []domain.JobState{
		domain.JobStateOffered, domain.JobStateLeased, domain.JobStateFetching, domain.JobStateEncoding, domain.JobStateChecking, domain.JobStateUploading, domain.JobStateVerifying,
	}
}

func EncodeJSON(v any) (*string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	s := string(raw)
	return &s, nil
}

var ErrJobNotFound = apperr.New(apperr.KindNotFound, "job_not_found", "no such job")

// TranscodeRepository stores jobs, their attempts, eligible files and skips.
type TranscodeRepository struct {
	db     *database.DB
	agents *AgentRepository
	store  *settings.Store
}

func NewTranscodeRepository(d *database.DB, agents *AgentRepository, store *settings.Store) *TranscodeRepository {
	return &TranscodeRepository{db: d, agents: agents, store: store}
}

func (r *TranscodeRepository) Job(ctx context.Context, id domain.JobID) (domain.Job, error) {
	row, err := JobIn(r.db.Conn(ctx), id)
	return row.Job(), err
}

func (r *TranscodeRepository) JobsForMediaFile(ctx context.Context, id domain.MediaFileID) ([]domain.Job, error) {
	var rows []models.JobRow
	if err := r.db.Conn(ctx).Where("media_file_id = ?", id).Order(models.NewestJobsFirst).Find(&rows).Error; err != nil {
		return nil, err
	}
	return publicJobs(rows), nil
}

func (r *TranscodeRepository) ActiveJobs(ctx context.Context) ([]domain.Job, error) {
	var rows []models.JobRow
	if err := r.db.Conn(ctx).Where("state IN ?", activeStates()).Order(models.OfferOrder).Find(&rows).Error; err != nil {
		return nil, err
	}
	return publicJobs(rows), nil
}

// expectedSavingPct is the share of a queued file a transcode usually saves, for the queue's estimate.
const expectedSavingPct = 40

func (r *TranscodeRepository) QueueSummary(ctx context.Context) (domain.QueueSummary, error) {
	counts, err := r.Counts(ctx)
	if err != nil {
		return domain.QueueSummary{}, err
	}
	var queuedBytes int64
	err = r.db.Conn(ctx).Model(&models.JobRow{}).Select("COALESCE(SUM(source_size), 0)").
		Where("state = ? AND kind = ?", domain.JobStateQueued, domain.JobKindTranscode).Scan(&queuedBytes).Error
	return domain.QueueSummary{Counts: counts, EstimatedSavedBytes: queuedBytes * expectedSavingPct / domain.TranscodePercent}, err
}

func (r *TranscodeRepository) Counts(ctx context.Context) (map[domain.JobState]int, error) {
	var rows []struct {
		State domain.JobState
		N     int
	}
	if err := r.db.Conn(ctx).Model(&models.JobRow{}).Select("state, COUNT(*) AS n").Group("state").Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := map[domain.JobState]int{}
	for _, row := range rows {
		counts[row.State] = row.N
	}
	return counts, nil
}

// Agents lists every agent, ordered by hostname, with the jobs it holds.
func (r *TranscodeRepository) Agents(ctx context.Context) ([]domain.Agent, error) {
	conn := r.db.Conn(ctx)
	agents, err := r.agents.AgentsRow(ctx, nil)
	if err != nil {
		return nil, err
	}
	var held []models.JobRow
	if err := conn.Where("agent_id IS NOT NULL AND state IN ?", SlotStates).Order(models.OfferOrder).Find(&held).Error; err != nil {
		return nil, err
	}
	byAgent := map[domain.AgentID][]domain.JobID{}
	for _, job := range held {
		byAgent[*job.AgentID] = append(byAgent[*job.AgentID], job.ID)
	}
	for i := range agents {
		agents[i].Jobs = byAgent[agents[i].ID]
		if agents[i].Jobs == nil {
			agents[i].Jobs = []domain.JobID{}
		}
	}
	return agents, nil
}

func (r *TranscodeRepository) IsExcluded(ctx context.Context, title domain.TitleID) (bool, error) {
	var n int64
	err := r.db.Conn(ctx).Model(&models.ExclusionRow{}).Where("scope = ? AND ref = ?", domain.ExcludeTitle, title).Count(&n).Error
	return n > 0, err
}

func (r *TranscodeRepository) Target(ctx context.Context) (domain.TranscodeTarget, error) {
	policy, err := PolicyKey.Get(ctx, r.store)
	return policy.Target(), err
}

// JobFilter narrows List. Empty fields match everything.
type JobFilter struct {
	States []domain.JobState
	Kind   domain.JobKind
	Limit  int
	// Offset skips this many jobs of the order, for the next page.
	Offset int
}

func (r *TranscodeRepository) filtered(ctx context.Context, f JobFilter) *gorm.DB {
	q := r.db.Conn(ctx).Model(&models.JobRow{})
	if len(f.States) > 0 {
		q = q.Where("state IN ?", f.States)
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	return q
}

// List returns jobs, those an agent holds first, then queued ones in offer order, then the rest newest first.
// Waiting jobs keep their place while they wait, so a page of the queue does not skip or repeat a job.
func (r *TranscodeRepository) List(ctx context.Context, f JobFilter) ([]models.JobRow, error) {
	waiting := append(activeStates(), domain.JobStateQueued)
	order := clause.OrderBy{Expression: clause.Expr{
		SQL: "CASE WHEN state IN (?) THEN 0 WHEN state = ? THEN 1 ELSE 2 END, " +
			"CASE WHEN state IN (?) THEN priority END DESC, CASE WHEN state IN (?) THEN queued_at END, " +
			"CASE WHEN state IN (?) THEN id END, updated_at DESC, id",
		Vars:               []any{activeStates(), domain.JobStateQueued, waiting, waiting, waiting},
		WithoutParentheses: true,
	}}
	var rows []models.JobRow
	err := r.filtered(ctx, f).Order(order).Limit(f.Limit).Offset(f.Offset).Find(&rows).Error
	return rows, err
}

// Total counts the jobs the filter matches, on every page.
func (r *TranscodeRepository) Total(ctx context.Context, f JobFilter) (int, error) {
	var n int64
	err := r.filtered(ctx, f).Count(&n).Error
	return int(n), err
}

// stagedFile is where a job stages its output, and whether the job may still need the file.
type stagedFile struct {
	Path   string
	Needed bool
}

// StagedFiles lists the staging path of every job that was ever offered.
func (r *TranscodeRepository) StagedFiles(ctx context.Context) ([]stagedFile, error) {
	var files []stagedFile
	err := r.db.Conn(ctx).Model(&models.JobRow{}).
		Select("staging_path AS path, state IN ? AS needed", domain.StagedNeededStates).
		Where("staging_path != ''").Scan(&files).Error
	return files, err
}

func publicJobs(rows []models.JobRow) []domain.Job {
	jobs := make([]domain.Job, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, row.Job())
	}
	return jobs
}

func JobIn(conn *gorm.DB, id domain.JobID) (models.JobRow, error) {
	var row models.JobRow
	err := conn.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, ErrJobNotFound
	}
	return row, err
}

// MoveJob applies changes to a job that is in one of from, and reports whether it was.
func MoveJob(tx *gorm.DB, id domain.JobID, from []domain.JobState, changes map[string]any) (bool, error) {
	result := tx.Model(&models.JobRow{}).Where("id = ? AND state IN ?", id, from).Updates(changes)
	return result.RowsAffected > 0, result.Error
}

// OpenJobFor returns the unfinished job of a kind for a file, if there is one.
func OpenJobFor(tx *gorm.DB, file domain.MediaFileID, kind domain.JobKind) (models.JobRow, bool, error) {
	var rows []models.JobRow
	err := tx.Where("media_file_id = ? AND kind = ? AND state IN ?", file, kind, domain.OpenStates).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return models.JobRow{}, false, err
	}
	return rows[0], true, nil
}

// OpenWhisperJob reports whether the file already has an unfinished Whisper job for the language.
func OpenWhisperJob(tx *gorm.DB, file domain.MediaFileID, language domain.Language) (bool, error) {
	var n int64
	err := tx.Model(&models.JobRow{}).Where("media_file_id = ? AND kind = ? AND language = ? AND state IN ?", file, domain.JobKindWhisper, language, domain.OpenStates).
		Count(&n).Error
	return n > 0, err
}

func OpenJobsWhere(tx *gorm.DB, where string, args ...any) ([]models.JobRow, error) {
	var rows []models.JobRow
	err := tx.Where(where, args...).Where("state IN ?", domain.OpenStates).Find(&rows).Error
	return rows, err
}

// FailuresOn counts the failed attempts an agent made at a job.
func FailuresOn(tx *gorm.DB, job domain.JobID, agent domain.AgentID) (int64, error) {
	var n int64
	err := tx.Model(&models.AttemptRow{}).Where("job_id = ? AND agent_id = ? AND outcome IN ?", job, agent, domain.FailedOutcomes).Count(&n).Error
	return n, err
}

func EndAttempt(tx *gorm.DB, job models.JobRow, outcome, reason string, at time.Time) error {
	return tx.Model(&models.AttemptRow{}).Where("job_id = ? AND attempt = ? AND ended_at IS NULL", job.ID, job.Attempt).
		Updates(map[string]any{"outcome": outcome, "error": reason, "ended_at": at}).Error
}

func SkipFor(tx *gorm.DB, file domain.MediaFileID) (models.SkipRow, bool, error) {
	var rows []models.SkipRow
	err := tx.Where("media_file_id = ?", file).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return models.SkipRow{}, false, err
	}
	return rows[0], true, nil
}

func SaveSkip(tx *gorm.DB, row models.SkipRow) error {
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func DeleteSkip(tx *gorm.DB, file domain.MediaFileID) error {
	return tx.Where("media_file_id = ?", file).Delete(&models.SkipRow{}).Error
}

// DoneUnderPolicy reports whether Magpie transcoded the file, or found it not worth it, under the policy.
func DoneUnderPolicy(tx *gorm.DB, file domain.MediaFileID, policyHash string) (bool, error) {
	var skips int64
	err := tx.Model(&models.SkipRow{}).Where("media_file_id = ? AND reason = ? AND policy_hash = ?", file, domain.SkipNotWorthIt, policyHash).
		Count(&skips).Error
	if err != nil || skips > 0 {
		return skips > 0, err
	}
	var swapped int64
	err = tx.Model(&models.JobRow{}).Where("media_file_id = ? AND kind = ? AND state = ? AND policy_hash = ?",
		file, domain.JobKindTranscode, domain.JobStateSwapped, policyHash).Count(&swapped).Error
	return swapped > 0, err
}

// ExcludedFile reports whether the title or the root folder holding the file is excluded.
func ExcludedFile(tx *gorm.DB, title domain.TitleID, rootFolder string) (bool, error) {
	var n int64
	err := tx.Model(&models.ExclusionRow{}).
		Where("(scope = ? AND ref = ?) OR (scope = ? AND ref = ?)", domain.ExcludeTitle, title, domain.ExcludeRootFolder, domain.CleanFolder(rootFolder)).
		Count(&n).Error
	return n > 0, err
}

// SkipCounts counts the skipped files that are still eligible, per reason.
func SkipCounts(conn *gorm.DB) (map[domain.SkipReason]int, error) {
	var rows []struct {
		Reason domain.SkipReason
		N      int
	}
	err := conn.Model(&models.SkipRow{}).Select("reason, COUNT(*) AS n").
		Where("media_file_id IN (?)", conn.Model(&models.EligibleFileRow{}).Select("media_file_id")).
		Group("reason").Scan(&rows).Error
	counts := map[domain.SkipReason]int{}
	for _, row := range rows {
		counts[row.Reason] = row.N
	}
	return counts, err
}

// EverPassed reports whether any agent, online or not, has passed the capability.
func EverPassed(tx *gorm.DB, c domain.Capability) (bool, error) {
	var n int64
	err := tx.Model(&models.PassedCapabilityRow{}).Where("capability = ?", c).Count(&n).Error
	return n > 0, err
}
