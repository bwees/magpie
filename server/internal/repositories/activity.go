package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	RefMediaFile domain.RefKind = "MEDIA_FILE"
	RefDownload  domain.RefKind = "DOWNLOAD"
	RefSearch    domain.RefKind = "SEARCH"
)

const transcodeStateSQL = "json_extract(steps, '$.transcode.state')"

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

// paged applies a Page to a query ordered newest first on column.
func paged(q *gorm.DB, column string, p domain.Page) *gorm.DB {
	if p.Before != nil {
		q = q.Where(column+" < ?", p.Before.UTC())
	}
	return q.Order(clause.OrderBy{Columns: []clause.OrderByColumn{
		{Column: clause.Column{Name: column}, Desc: true},
		{Column: clause.Column{Name: "id"}, Desc: true},
	}}).Limit(p.EffectiveLimit())
}

func (r *ActivityRepository) Timeline(ctx context.Context, title domain.TitleID, p domain.Page) ([]domain.TimelineEntry, error) {
	return r.TimelineRow(ctx, title, false, p)
}

// TimelineRow returns a title's entries, newest first; milestonesOnly leaves out the steps between milestones.
func (r *ActivityRepository) TimelineRow(ctx context.Context, title domain.TitleID, milestonesOnly bool, p domain.Page) ([]domain.TimelineEntry, error) {
	q := r.db.Conn(ctx).Where("title_id = ?", title)
	if milestonesOnly {
		q = q.Where("(type IN ? OR severity = ?)", MilestoneTypes, domain.SeverityError)
	}
	var rows []models.TimelineRow
	if err := paged(q, "at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return Convert(rows, models.TimelineRow.Entry)
}

// History returns the history rows that match f, newest first, without hidden event types.
func (r *ActivityRepository) History(ctx context.Context, f events.HistoryFilter, p domain.Page) ([]domain.TimelineEntry, error) {
	q := r.db.Conn(ctx).Where("type NOT IN ?", hiddenHistoryTypes)
	if least := domain.SeverityAtLeast(f.MinSeverity); least != nil {
		q = q.Where("severity IN ?", least)
	}
	switch f.Category {
	case "":
	case events.CategoryNeedsYou:
		q = q.Where("severity IN ?", domain.SeverityAtLeast(domain.NeedsYouSeverity))
	default:
		q = q.Where("type IN ?", events.CategoryTypes[f.Category])
	}
	if f.Search != "" {
		pattern := domain.LikePattern(f.Search)
		q = q.Where(`(LOWER(title_name) LIKE ? ESCAPE '\' OR LOWER(topic_name) LIKE ? ESCAPE '\')`, pattern, pattern)
	}
	var rows []models.HistoryRow
	if err := paged(q, "at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return Convert(rows, models.HistoryRow.Entry)
}

func (r *ActivityRepository) Pipeline(ctx context.Context, title domain.TitleID) ([]domain.PipelineRow, error) {
	var rows []models.PipelineRow
	if err := r.db.Conn(ctx).Where("title_id = ?", title).Order("season, number, episode_id").Find(&rows).Error; err != nil {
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
	var rows []models.PipelineRow
	if err := r.db.Conn(ctx).Where("title_id IN ?", titles).Order("title_id, season, number, episode_id").Find(&rows).Error; err != nil {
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
	var rows []models.PipelineRow
	err := r.db.Conn(ctx).
		Where("(failed = ? AND stage IN ?) OR "+transcodeStateSQL+" = ?",
			false, []domain.PipelineStage{domain.StageSearching, domain.StageDownloading, domain.StageImporting}, domain.StepRunning).
		Order("updated_at DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return Convert(rows, models.PipelineRow.Row)
}

// RecentTitles lists titles by their most recent pipeline change, newest first.
func (r *ActivityRepository) RecentTitles(ctx context.Context, limit int) ([]domain.TitleID, error) {
	var titles []domain.TitleID
	err := r.db.Conn(ctx).Model(&models.PipelineRow{}).Select("title_id").Group("title_id").
		Order("MAX(updated_at) DESC, MAX(last_event_id) DESC").Limit(limit).Pluck("title_id", &titles).Error
	return titles, err
}

func (r *ActivityRepository) Notifications(ctx context.Context, user domain.UserID, unreadOnly bool, p domain.Page) ([]domain.Notification, error) {
	q := r.db.Conn(ctx).Where("user_id = ?", user)
	if unreadOnly {
		q = q.Where(domain.UnreadCondition)
	}
	var rows []models.NotificationRow
	if err := paged(q, "created_at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return Convert(rows, func(n models.NotificationRow) (domain.Notification, error) { return n.Notification(), nil })
}

func (r *ActivityRepository) UnreadCount(ctx context.Context, user domain.UserID) (int, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&models.NotificationRow{}).Where("user_id = ? AND "+domain.UnreadCondition, user).Count(&count).Error
	return int(count), err
}

// insertOnce leaves a row that exists as it is, because an import can bring the same history again.
func insertOnce(tx *gorm.DB, row any) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

func (r *ActivityRepository) AddTimeline(ctx context.Context, title domain.TitleID, e domain.TimelineEntry) error {
	row, err := newTimelineRow(title, e)
	if err != nil {
		return err
	}
	return insertOnce(r.db.Conn(ctx), &row)
}

func (r *ActivityRepository) AddHistory(ctx context.Context, e domain.TimelineEntry) error {
	row, err := newHistoryRow(e)
	if err != nil {
		return err
	}
	return insertOnce(r.db.Conn(ctx), &row)
}

func (r *ActivityRepository) DeleteTimeline(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.TimelineRow{}).Error
}

func (r *ActivityRepository) DeletePipeline(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.PipelineRow{}).Error
}

func (r *ActivityRepository) PipelineRows(ctx context.Context, title domain.TitleID, episodes []string) ([]models.PipelineRow, error) {
	q := r.db.Conn(ctx).Where("title_id = ?", title)
	if episodes != nil {
		q = q.Where("episode_id IN ?", episodes)
	}
	var rows []models.PipelineRow
	return rows, q.Order("season, number, episode_id").Find(&rows).Error
}

func (r *ActivityRepository) PipelineRowsOfFile(ctx context.Context, file domain.MediaFileID) ([]models.PipelineRow, error) {
	var rows []models.PipelineRow
	return rows, r.db.Conn(ctx).Where("media_file_id = ?", file).Order("season, number, episode_id").Find(&rows).Error
}

func (r *ActivityRepository) PipelineRowsDownloading(ctx context.Context, download domain.DownloadID) ([]models.PipelineRow, error) {
	var rows []models.PipelineRow
	return rows, r.db.Conn(ctx).Where("download_id = ?", download).Order("season, number, episode_id").Find(&rows).Error
}

func (r *ActivityRepository) Renumber(ctx context.Context, title domain.TitleID, move events.EpisodeMove) error {
	return r.db.Conn(ctx).Model(&models.PipelineRow{}).Where("title_id = ? AND episode_id = ?", title, move.Episode).
		Updates(map[string]any{"season": move.ToSeason, "number": move.ToNo}).Error
}

// UnsettledRows are the rows waiting on a download or on a running transcode job.
func (r *ActivityRepository) UnsettledRows(ctx context.Context) ([]models.PipelineRow, error) {
	var rows []models.PipelineRow
	err := r.db.Conn(ctx).
		Where("download = ? OR "+transcodeStateSQL+" = ?", domain.DownloadActive, domain.StepRunning).
		Find(&rows).Error
	return rows, err
}

// SavePipelineRow upserts: a movie's episode key is "", which gorm's Save would take for an unset key.
func (r *ActivityRepository) SavePipelineRow(ctx context.Context, row *models.PipelineRow) error {
	return r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(row).Error
}

func (r *ActivityRepository) Remember(ctx context.Context, kind domain.RefKind, ref string, title domain.TitleID, episodes []domain.EpisodeID) error {
	encoded, err := encodeEpisodes(episodes)
	if err != nil {
		return err
	}
	return r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&models.RefRow{Kind: kind, Ref: ref, TitleID: string(title), EpisodeIDs: encoded}).Error
}

// Lookup returns what a media file, download or search belongs to.
func (r *ActivityRepository) Lookup(ctx context.Context, kind domain.RefKind, ref string) (domain.TitleID, []domain.EpisodeID, bool, error) {
	var row models.RefRow
	err := r.db.Conn(ctx).Where("kind = ? AND ref = ?", kind, ref).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	episodes, err := models.DecodeEpisodes(row.EpisodeIDs)
	return domain.TitleID(row.TitleID), episodes, err == nil, err
}

func (r *ActivityRepository) MarkRemoved(ctx context.Context, title domain.TitleID, at time.Time) error {
	return insertOnce(r.db.Conn(ctx), &models.RemovedTitleRow{TitleID: string(title), RemovedAt: at.UTC()})
}

func (r *ActivityRepository) Removed(ctx context.Context, title domain.TitleID) (bool, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&models.RemovedTitleRow{}).Where("title_id = ?", title).Count(&count).Error
	return count > 0, err
}

// PruneHistory deletes history rows recorded before cutoff.
func (r *ActivityRepository) PruneHistory(ctx context.Context, cutoff time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Where("at < ?", cutoff.UTC()).Delete(&models.HistoryRow{}).Error
	})
}
