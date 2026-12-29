package repositories

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// AgentHeld are the states in which an agent holds the job and must heartbeat it.
var AgentHeld = []domain.JobState{domain.JobStateLeased, domain.JobStateFetching, domain.JobStateEncoding, domain.JobStateChecking, domain.JobStateUploading}

// SlotStates are the states that take a device slot: offered or held by an agent.
var SlotStates = append([]domain.JobState{domain.JobStateOffered}, AgentHeld...)

var activeStates = append(slices.Clone(SlotStates), domain.JobStateVerifying)

var offerOrder = []ant.Sort{ant.F(&models.Jobs.Priority).Desc(), ant.F(&models.Jobs.QueuedAt).Asc(), ant.F(&models.Jobs.ID).Asc()}

var ErrJobNotFound = apperr.New(apperr.KindNotFound, "job_not_found", "no such job")

// TranscodeRepository stores jobs, their attempts, eligible files and skips.
type TranscodeRepository struct {
	db     *database.DB
	agents *AgentRepository
}

func NewTranscodeRepository(d *database.DB, agents *AgentRepository) *TranscodeRepository {
	return &TranscodeRepository{db: d, agents: agents}
}

func (r *TranscodeRepository) Job(ctx context.Context, id domain.JobID) (domain.Job, error) {
	row, err := r.JobRow(ctx, id)
	return row.Job(), err
}

func (r *TranscodeRepository) JobRow(ctx context.Context, id domain.JobID) (models.JobRow, error) {
	row, err := one(database.Tables(ctx, r.db).Jobs.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, ErrJobNotFound
	}
	return row, err
}

func (r *TranscodeRepository) InsertJob(ctx context.Context, row models.JobRow) error {
	return database.Tables(ctx, r.db).Jobs.Insert(ctx, &row)
}

func (r *TranscodeRepository) DeleteJob(ctx context.Context, id domain.JobID) error {
	return database.Tables(ctx, r.db).Jobs.DeleteByID(ctx, id)
}

// countOf is how many rows have the key.
type countOf[K comparable] struct {
	Key K
	N   int64
}

var (
	stateCounts = ant.Fields[countOf[domain.JobState]]()
	skipCounts  = ant.Fields[countOf[domain.SkipReason]]()
)

func countBy[T any, K comparable](ctx context.Context, q *ant.Query[T], key *K, counts *countOf[K]) (map[K]int, error) {
	rows, err := ant.Project[countOf[K]](q.GroupBy(key), ant.Into(&counts.Key, key), ant.IntoExpr(&counts.N, ant.Count())).All(ctx)
	byKey := make(map[K]int, len(rows))
	for _, row := range rows {
		byKey[row.Key] = int(row.N)
	}
	return byKey, err
}

func (r *TranscodeRepository) Counts(ctx context.Context) (map[domain.JobState]int, error) {
	return countBy(ctx, database.Tables(ctx, r.db).Jobs.Query(), &models.Jobs.State, stateCounts)
}

// Agents lists every agent, ordered by hostname, with the jobs it holds.
func (r *TranscodeRepository) Agents(ctx context.Context) ([]domain.Agent, error) {
	agents, err := r.agents.Agents(ctx)
	if err != nil {
		return nil, err
	}
	held, err := r.JobsInSlots(ctx)
	if err != nil {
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

// JobsInSlots lists the jobs that take a slot of an agent, in offer order.
func (r *TranscodeRepository) JobsInSlots(ctx context.Context) ([]models.JobRow, error) {
	return all(database.Tables(ctx, r.db).Jobs.Where(ant.IsNotNull(&models.Jobs.AgentID), ant.In(&models.Jobs.State, SlotStates...)).Order(offerOrder...).All(ctx))
}

// JobFilter narrows List. Empty fields match everything.
type JobFilter struct {
	States []domain.JobState
	Kind   domain.JobKind
	Limit  int
	// Offset skips this many jobs of the order, for the next page.
	Offset int
}

func (r *TranscodeRepository) filtered(ctx context.Context, f JobFilter) *ant.Query[models.JobRow] {
	q := database.Tables(ctx, r.db).Jobs.Query()
	if len(f.States) > 0 {
		q = q.Where(ant.In(&models.Jobs.State, f.States...))
	}
	if f.Kind != "" {
		q = q.Where(ant.Eq(&models.Jobs.Kind, f.Kind))
	}
	return q
}

// List returns jobs, those an agent holds first, then queued ones in offer order, then the rest newest first.
// Waiting jobs keep their place while they wait, so a page of the queue does not skip or repeat a job.
func (r *TranscodeRepository) List(ctx context.Context, f JobFilter) ([]models.JobRow, error) {
	active, queued := ant.In(&models.Jobs.State, activeStates...), ant.Eq(&models.Jobs.State, domain.JobStateQueued)
	waiting := ant.Or(active, queued)
	return all(r.filtered(ctx, f).Order(
		ant.Case[int]().When(active, 0).When(queued, 1).Else(2).Asc(),
		ant.Case[int]().WhenExpr(waiting, ant.Col(&models.Jobs.Priority)).End().Desc(),
		ant.Case[time.Time]().WhenExpr(waiting, ant.Col(&models.Jobs.QueuedAt)).End().Asc(),
		ant.Case[domain.JobID]().WhenExpr(waiting, ant.Col(&models.Jobs.ID)).End().Asc(),
		ant.F(&models.Jobs.UpdatedAt).Desc(),
		ant.F(&models.Jobs.ID).Asc(),
	).Limit(f.Limit).Offset(f.Offset).All(ctx))
}

// Total counts the jobs the filter matches, on every page.
func (r *TranscodeRepository) Total(ctx context.Context, f JobFilter) (int, error) {
	n, err := r.filtered(ctx, f).Count(ctx)
	return int(n), err
}

// StagedFiles has the staging path of every job that was ever offered, and whether a job may still need the file.
func (r *TranscodeRepository) StagedFiles(ctx context.Context) (map[string]bool, error) {
	rows, err := database.Tables(ctx, r.db).Jobs.Where(ant.Ne(&models.Jobs.StagingPath, "")).
		Column(&models.Jobs.StagingPath).Column(&models.Jobs.State).All(ctx)
	needed := make(map[string]bool, len(rows))
	for _, row := range rows {
		needed[row.StagingPath] = needed[row.StagingPath] || slices.Contains(domain.StagedNeededStates, row.State)
	}
	return needed, err
}

// OfferableJobs lists the queued jobs that may start now, in offer order.
func (r *TranscodeRepository) OfferableJobs(ctx context.Context, now time.Time, transcodes bool) ([]models.JobRow, error) {
	q := database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.State, domain.JobStateQueued),
		ant.Or(ant.IsNull(&models.Jobs.NotBefore), ant.Lte(&models.Jobs.NotBefore, &now)))
	if !transcodes {
		q = q.Where(ant.Ne(&models.Jobs.Kind, domain.JobKindTranscode))
	}
	return all(q.Order(offerOrder...).All(ctx))
}

// OffersBefore lists the offers from before cutoff that no agent accepted.
func (r *TranscodeRepository) OffersBefore(ctx context.Context, cutoff time.Time) ([]models.JobRow, error) {
	return r.jobs(ctx, ant.Eq(&models.Jobs.State, domain.JobStateOffered), ant.Lt(&models.Jobs.OfferedAt, &cutoff))
}

func (r *TranscodeRepository) ExpiredLeases(ctx context.Context, now time.Time) ([]models.JobRow, error) {
	return r.jobs(ctx, ant.In(&models.Jobs.State, AgentHeld...), ant.Lt(&models.Jobs.LeaseExpiresAt, &now))
}

func (r *TranscodeRepository) VerifiedTranscodes(ctx context.Context, file domain.MediaFileID) ([]models.JobRow, error) {
	return r.jobs(ctx, ant.Eq(&models.Jobs.MediaFileID, file), ant.Eq(&models.Jobs.Kind, domain.JobKindTranscode),
		ant.Eq(&models.Jobs.State, domain.JobStateVerified))
}

func (r *TranscodeRepository) OpenJobsOfFile(ctx context.Context, file domain.MediaFileID) ([]models.JobRow, error) {
	return r.jobs(ctx, ant.Eq(&models.Jobs.MediaFileID, file), ant.In(&models.Jobs.State, domain.OpenStates...))
}

func (r *TranscodeRepository) OpenJobsOfTitle(ctx context.Context, title domain.TitleID) ([]models.JobRow, error) {
	return r.jobs(ctx, ant.Eq(&models.Jobs.TitleID, title), ant.In(&models.Jobs.State, domain.OpenStates...))
}

func (r *TranscodeRepository) jobs(ctx context.Context, conditions ...ant.Cond) ([]models.JobRow, error) {
	return all(database.Tables(ctx, r.db).Jobs.Where(conditions...).All(ctx))
}

// OpenTranscode returns the unfinished transcode of a file, or apperr.ErrNotFound.
func (r *TranscodeRepository) OpenTranscode(ctx context.Context, file domain.MediaFileID) (models.JobRow, error) {
	return one(database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.MediaFileID, file), ant.Eq(&models.Jobs.Kind, domain.JobKindTranscode),
		ant.In(&models.Jobs.State, domain.OpenStates...)).First(ctx))
}

// HasOpenWhisper reports whether the file already has an unfinished Whisper job for the language.
func (r *TranscodeRepository) HasOpenWhisper(ctx context.Context, file domain.MediaFileID, language domain.Language) (bool, error) {
	return database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.MediaFileID, file), ant.Eq(&models.Jobs.Kind, domain.JobKindWhisper),
		ant.Eq(&models.Jobs.Language, language), ant.In(&models.Jobs.State, domain.OpenStates...)).Exists(ctx)
}

// BacklogCount counts the queued transcodes of files that a library scan or a migration found.
func (r *TranscodeRepository) BacklogCount(ctx context.Context) (int64, error) {
	return database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.State, domain.JobStateQueued), ant.Eq(&models.Jobs.Kind, domain.JobKindTranscode),
		ant.Ne(&models.Jobs.Origin, domain.OriginDownload)).Count(ctx)
}

// agentSizes are the sizes of the files that an agent transcoded.
type agentSizes struct {
	AgentID *domain.AgentID
	Before  int64
	After   int64
}

var sizes = ant.Fields[agentSizes]()

// SavedBytes is what each agent's swapped transcodes saved.
func (r *TranscodeRepository) SavedBytes(ctx context.Context) (map[domain.AgentID]int64, error) {
	swapped := database.Tables(ctx, r.db).Jobs.Where(ant.Eq(&models.Jobs.State, domain.JobStateSwapped), ant.IsNotNull(&models.Jobs.AgentID))
	rows, err := ant.Project[agentSizes](swapped.GroupBy(&models.Jobs.AgentID),
		ant.Into(&sizes.AgentID, &models.Jobs.AgentID),
		ant.IntoExpr(&sizes.Before, ant.Sum(&models.Jobs.SourceSize)),
		ant.IntoExpr(&sizes.After, ant.Sum(&models.Jobs.OutputSize)),
	).All(ctx)
	saved := make(map[domain.AgentID]int64, len(rows))
	for _, row := range rows {
		saved[*row.AgentID] = row.Before - row.After
	}
	return saved, err
}

func (r *TranscodeRepository) StartAttempt(ctx context.Context, row models.AttemptRow) error {
	return only(database.Tables(ctx, r.db).JobAttempts.Upsert(ctx, &row, ant.OnConflict(&models.JobAttempts.JobID).And(ant.F(&models.JobAttempts.Attempt))))
}

func (r *TranscodeRepository) EndAttempt(ctx context.Context, job models.JobRow, outcome, reason string, at time.Time) error {
	return only(database.Tables(ctx, r.db).JobAttempts.
		Where(ant.Eq(&models.JobAttempts.JobID, job.ID), ant.Eq(&models.JobAttempts.Attempt, job.Attempt), ant.IsNull(&models.JobAttempts.EndedAt)).
		Update(ctx, ant.Set(&models.JobAttempts.Outcome, outcome), ant.Set(&models.JobAttempts.Error, reason), ant.Set(&models.JobAttempts.EndedAt, &at)))
}

func (r *TranscodeRepository) DeleteAttempts(ctx context.Context, job domain.JobID) error {
	return only(database.Tables(ctx, r.db).JobAttempts.Where(ant.Eq(&models.JobAttempts.JobID, job)).Delete(ctx))
}

// FailuresOn counts the failed attempts an agent made at a job.
func (r *TranscodeRepository) FailuresOn(ctx context.Context, job domain.JobID, agent domain.AgentID) (int64, error) {
	return database.Tables(ctx, r.db).JobAttempts.Where(ant.Eq(&models.JobAttempts.JobID, job), ant.Eq(&models.JobAttempts.AgentID, agent),
		ant.In(&models.JobAttempts.Outcome, domain.FailedOutcomes...)).Count(ctx)
}

// BadOutputsBefore counts the attempts before job's current one whose output failed its checks.
func (r *TranscodeRepository) BadOutputsBefore(ctx context.Context, job models.JobRow) (int64, error) {
	return database.Tables(ctx, r.db).JobAttempts.Where(ant.Eq(&models.JobAttempts.JobID, job.ID), ant.Lt(&models.JobAttempts.Attempt, job.Attempt),
		ant.Eq(&models.JobAttempts.Outcome, domain.OutcomeFailedChecks)).Count(ctx)
}
