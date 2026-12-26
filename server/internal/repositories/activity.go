package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/skudra-go/ant"
)

const (
	RefMediaFile domain.RefKind = "MEDIA_FILE"
	RefDownload  domain.RefKind = "DOWNLOAD"
	RefSearch    domain.RefKind = "SEARCH"
)

var transcodeRuns = ant.JSONText(&models.PipelineRows.Steps, "transcode", "state").Eq(string(domain.StepRunning))

// ActivityRepository stores Activity's projections.
type ActivityRepository struct {
	db *database.DB
}

func NewActivityRepository(d *database.DB) *ActivityRepository {
	return &ActivityRepository{db: d}
}

func encodeEpisodes(episodes []domain.EpisodeID) (string, error) {
	if len(episodes) == 0 {
		return domain.EmptyJSONList, nil
	}
	return models.EncodeJSON(episodes)
}

func newTimelineRow(title domain.TitleID, e domain.TimelineEntry) (models.TimelineRow, error) {
	episodes, err := encodeEpisodes(e.Episodes)
	return models.TimelineRow{
		ID:         e.EventID,
		EventID:    e.EventID,
		TitleID:    string(title),
		EpisodeIDs: episodes,
		Type:       e.Type,
		Severity:   e.Severity,
		Text:       e.Text,
		Detail:     e.Detail,
		At:         e.At.UTC(),
	}, err
}

func newHistoryRow(e domain.TimelineEntry) (models.HistoryRow, error) {
	episodes, err := encodeEpisodes(e.Episodes)
	row := models.HistoryRow{
		ID:         e.EventID,
		EventID:    e.EventID,
		Type:       e.Type,
		Severity:   e.Severity,
		TitleName:  e.TitleName,
		Topic:      e.Topic,
		TopicName:  e.TopicName,
		EpisodeIDs: episodes,
		Summary:    e.Text,
		Detail:     e.Detail,
		At:         e.At.UTC(),
	}
	if e.Title != nil {
		title := string(*e.Title)
		row.TitleID = &title
	}
	return row, err
}

func Convert[R any, T any](rows []R, fn func(R) (T, error)) ([]T, error) {
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		item, err := fn(row)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// paged applies a Page to a query, newest first by at.
func paged[T any](q *ant.Query[T], at *time.Time, id *string, p domain.Page) *ant.Query[T] {
	if p.Before != nil {
		q = q.Where(ant.Lt(at, p.Before.UTC()))
	}
	return q.OrderByDesc(at).ThenByDesc(id).Limit(p.EffectiveLimit())
}

// Timeline returns a title's entries, newest first; milestonesOnly leaves out the steps between milestones.
func (r *ActivityRepository) Timeline(ctx context.Context, title domain.TitleID, milestonesOnly bool, p domain.Page) ([]domain.TimelineEntry, error) {
	q := database.Tables(ctx, r.db).TimelineEntries.Where(ant.Eq(&models.TimelineEntries.TitleID, string(title)))
	if milestonesOnly {
		q = q.Where(ant.Or(ant.In(&models.TimelineEntries.Type, MilestoneTypes...), ant.Eq(&models.TimelineEntries.Severity, domain.SeverityError)))
	}
	rows, err := all(paged(q, &models.TimelineEntries.At, &models.TimelineEntries.ID, p).All(ctx))
	if err != nil {
		return nil, err
	}
	return Convert(rows, models.TimelineRow.Entry)
}

// History returns the history rows that match f, newest first, without hidden event types.
func (r *ActivityRepository) History(ctx context.Context, f events.HistoryFilter, p domain.Page) ([]domain.TimelineEntry, error) {
	q := database.Tables(ctx, r.db).HistoryEntries.Where(ant.NotIn(&models.HistoryEntries.Type, hiddenHistoryTypes...))
	if least := domain.SeverityAtLeast(f.MinSeverity); least != nil {
		q = q.Where(ant.In(&models.HistoryEntries.Severity, least...))
	}
	switch f.Category {
	case "":
	case events.CategoryNeedsYou:
		q = q.Where(ant.In(&models.HistoryEntries.Severity, domain.SeverityAtLeast(domain.NeedsYouSeverity)...))
	default:
		q = q.Where(ant.In(&models.HistoryEntries.Type, events.CategoryTypes[f.Category]...))
	}
	if f.Search != "" {
		q = q.Where(ant.Or(ant.IContains(&models.HistoryEntries.TitleName, f.Search), ant.IContains(&models.HistoryEntries.TopicName, f.Search)))
	}
	rows, err := all(paged(q, &models.HistoryEntries.At, &models.HistoryEntries.ID, p).All(ctx))
	if err != nil {
		return nil, err
	}
	return Convert(rows, models.HistoryRow.Entry)
}

// pipelineRows returns rows in the order of the seasons and the episodes.
func (r *ActivityRepository) pipelineRows(ctx context.Context, conditions ...ant.Cond) ([]models.PipelineRow, error) {
	return all(database.Tables(ctx, r.db).PipelineRows.Where(conditions...).
		OrderBy(&models.PipelineRows.Season).ThenBy(&models.PipelineRows.Number).ThenBy(&models.PipelineRows.EpisodeID).All(ctx))
}

func (r *ActivityRepository) Pipeline(ctx context.Context, title domain.TitleID) ([]domain.PipelineRow, error) {
	rows, err := r.PipelineRows(ctx, title, nil)
	if err != nil {
		return nil, err
	}
	return Convert(rows, models.PipelineRow.Row)
}

// PipelineOf returns the rows of each listed title in season/number order. Titles without rows are absent.
func (r *ActivityRepository) PipelineOf(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID][]domain.PipelineRow, error) {
	byTitle := map[domain.TitleID][]domain.PipelineRow{}
	if len(titles) == 0 {
		return byTitle, nil
	}
	ids := make([]string, 0, len(titles))
	for _, title := range titles {
		ids = append(ids, string(title))
	}
	rows, err := r.pipelineRows(ctx, ant.In(&models.PipelineRows.TitleID, ids...))
	if err != nil {
		return nil, err
	}
	for _, stored := range rows {
		row, err := stored.Row()
		if err != nil {
			return nil, err
		}
		byTitle[row.Title] = append(byTitle[row.Title], row)
	}
	return byTitle, nil
}

// ActivePipeline returns rows moving through the main stages or transcoding, most recently changed first.
func (r *ActivityRepository) ActivePipeline(ctx context.Context, limit int) ([]domain.PipelineRow, error) {
	moves := ant.And(
		ant.Eq(&models.PipelineRows.Failed, false),
		ant.In(&models.PipelineRows.Stage, domain.StageSearching, domain.StageDownloading, domain.StageImporting),
	)
	rows, err := all(database.Tables(ctx, r.db).PipelineRows.Where(ant.Or(moves, transcodeRuns)).OrderByDesc(&models.PipelineRows.UpdatedAt).Limit(limit).All(ctx))
	if err != nil {
		return nil, err
	}
	return Convert(rows, models.PipelineRow.Row)
}

// RecentTitles lists titles by their most recent pipeline change, newest first.
func (r *ActivityRepository) RecentTitles(ctx context.Context, limit int) ([]domain.TitleID, error) {
	newest := database.Tables(ctx, r.db).PipelineRows.GroupBy(&models.PipelineRows.TitleID).
		Order(ant.Max(&models.PipelineRows.UpdatedAt).Desc(), ant.Max(&models.PipelineRows.LastEventID).Desc()).Limit(limit)
	rows, err := ant.Project[models.PipelineRow](newest, ant.Into(&models.PipelineRows.TitleID, &models.PipelineRows.TitleID)).All(ctx)
	titles := make([]domain.TitleID, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, domain.TitleID(row.TitleID))
	}
	return titles, err
}

// AddTimeline leaves an entry that exists as it is, because an import can bring the same history again.
func (r *ActivityRepository) AddTimeline(ctx context.Context, title domain.TitleID, e domain.TimelineEntry) error {
	row, err := newTimelineRow(title, e)
	if err != nil {
		return err
	}
	return only(database.Tables(ctx, r.db).TimelineEntries.Upsert(ctx, &row, ant.OnConflict(&models.TimelineEntries.ID).DoNothing()))
}

// AddHistory leaves an entry that exists as it is, because an import can bring the same history again.
func (r *ActivityRepository) AddHistory(ctx context.Context, e domain.TimelineEntry) error {
	row, err := newHistoryRow(e)
	if err != nil {
		return err
	}
	return only(database.Tables(ctx, r.db).HistoryEntries.Upsert(ctx, &row, ant.OnConflict(&models.HistoryEntries.ID).DoNothing()))
}

func (r *ActivityRepository) DeleteTimeline(ctx context.Context, title domain.TitleID) error {
	return only(database.Tables(ctx, r.db).TimelineEntries.Where(ant.Eq(&models.TimelineEntries.TitleID, string(title))).Delete(ctx))
}

func (r *ActivityRepository) DeletePipeline(ctx context.Context, title domain.TitleID) error {
	return only(database.Tables(ctx, r.db).PipelineRows.Where(ant.Eq(&models.PipelineRows.TitleID, string(title))).Delete(ctx))
}

// PipelineRows returns the title's rows for these episodes, or all its rows when episodes is nil.
func (r *ActivityRepository) PipelineRows(ctx context.Context, title domain.TitleID, episodes []string) ([]models.PipelineRow, error) {
	conditions := []ant.Cond{ant.Eq(&models.PipelineRows.TitleID, string(title))}
	if episodes != nil {
		conditions = append(conditions, ant.In(&models.PipelineRows.EpisodeID, episodes...))
	}
	return r.pipelineRows(ctx, conditions...)
}

func (r *ActivityRepository) PipelineRowsOfFile(ctx context.Context, file domain.MediaFileID) ([]models.PipelineRow, error) {
	return r.pipelineRows(ctx, ant.Eq(&models.PipelineRows.MediaFileID, string(file)))
}

func (r *ActivityRepository) PipelineRowsDownloading(ctx context.Context, download domain.DownloadID) ([]models.PipelineRow, error) {
	return r.pipelineRows(ctx, ant.Eq(&models.PipelineRows.DownloadID, string(download)))
}

func (r *ActivityRepository) Renumber(ctx context.Context, title domain.TitleID, move events.EpisodeMove) error {
	return only(database.Tables(ctx, r.db).PipelineRows.
		Where(ant.Eq(&models.PipelineRows.TitleID, string(title)), ant.Eq(&models.PipelineRows.EpisodeID, string(move.Episode))).
		Update(ctx, ant.Set(&models.PipelineRows.Season, move.ToSeason), ant.Set(&models.PipelineRows.Number, move.ToNo)))
}

// UnsettledRows are the rows waiting on a download or on a running transcode job.
func (r *ActivityRepository) UnsettledRows(ctx context.Context) ([]models.PipelineRow, error) {
	return all(database.Tables(ctx, r.db).PipelineRows.Where(ant.Or(ant.Eq(&models.PipelineRows.Download, domain.DownloadActive), transcodeRuns)).All(ctx))
}

func (r *ActivityRepository) SavePipelineRow(ctx context.Context, row *models.PipelineRow) error {
	return only(database.Tables(ctx, r.db).PipelineRows.Upsert(ctx, row, ant.OnConflict(&models.PipelineRows.TitleID).And(ant.F(&models.PipelineRows.EpisodeID))))
}

func (r *ActivityRepository) Remember(ctx context.Context, kind domain.RefKind, ref string, title domain.TitleID, episodes []domain.EpisodeID) error {
	encoded, err := encodeEpisodes(episodes)
	if err != nil {
		return err
	}
	row := &models.RefRow{Kind: kind, Ref: ref, TitleID: string(title), EpisodeIDs: encoded}
	return only(database.Tables(ctx, r.db).EventRefs.Upsert(ctx, row, ant.OnConflict(&models.EventRefs.Kind).And(ant.F(&models.EventRefs.Ref))))
}

// Lookup returns what a media file, download or search belongs to.
func (r *ActivityRepository) Lookup(ctx context.Context, kind domain.RefKind, ref string) (domain.TitleID, []domain.EpisodeID, bool, error) {
	row, err := database.Tables(ctx, r.db).EventRefs.Where(ant.Eq(&models.EventRefs.Kind, kind), ant.Eq(&models.EventRefs.Ref, ref)).First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	episodes, err := models.DecodeEpisodes(row.EpisodeIDs)
	return domain.TitleID(row.TitleID), episodes, err == nil, err
}

func (r *ActivityRepository) MarkRemoved(ctx context.Context, title domain.TitleID, at time.Time) error {
	row := &models.RemovedTitleRow{TitleID: string(title), RemovedAt: at.UTC()}
	return only(database.Tables(ctx, r.db).RemovedTitles.Upsert(ctx, row, ant.OnConflict(&models.RemovedTitles.TitleID).DoNothing()))
}

func (r *ActivityRepository) Removed(ctx context.Context, title domain.TitleID) (bool, error) {
	return database.Tables(ctx, r.db).RemovedTitles.Where(ant.Eq(&models.RemovedTitles.TitleID, string(title))).Exists(ctx)
}

// PruneHistory deletes history rows recorded before cutoff.
func (r *ActivityRepository) PruneHistory(ctx context.Context, cutoff time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).HistoryEntries.Where(ant.Lt(&models.HistoryEntries.At, cutoff.UTC())).Delete(ctx))
	})
}
