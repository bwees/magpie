package activity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/db"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	movieEpisode  = ""
	emptyJSONList = "[]"
	// unreadCondition selects unread notifications. A notice whose problem cleared is not unread.
	unreadCondition = "read_at IS NULL AND resolved_at IS NULL"
)

type refKind string

const (
	refMediaFile refKind = "MEDIA_FILE"
	refDownload  refKind = "DOWNLOAD"
	refSearch    refKind = "SEARCH"
)

type timelineRow struct {
	ID         string `gorm:"primaryKey"`
	EventID    string `gorm:"column:event_id"`
	TitleID    string `gorm:"column:title_id"`
	EpisodeIDs string `gorm:"column:episode_ids"`
	Type       string
	Severity   api.Severity
	Text       string
	Detail     string
	At         time.Time
}

func (timelineRow) TableName() string { return "activity_timeline" }

type historyRow struct {
	ID         string       `gorm:"primaryKey"`
	EventID    string       `gorm:"column:event_id"`
	Type       string       `gorm:"column:type"`
	Severity   api.Severity `gorm:"column:severity"`
	TitleID    *string      `gorm:"column:title_id"`
	TitleName  string       `gorm:"column:title_name"`
	Topic      string
	TopicName  string `gorm:"column:topic_name"`
	EpisodeIDs string `gorm:"column:episode_ids"`
	Summary    string `gorm:"column:summary"`
	Detail     string `gorm:"column:detail"`
	At         time.Time
}

func (historyRow) TableName() string { return "activity_history" }

type pipelineRow struct {
	TitleID     string `gorm:"column:title_id;primaryKey"`
	EpisodeID   string `gorm:"column:episode_id;primaryKey"`
	Season      int
	Number      int
	Wanted      bool
	Search      searchFacet
	Download    downloadFacet
	DownloadID  string `gorm:"column:download_id"`
	File        fileFacet
	MediaFileID string `gorm:"column:media_file_id"`
	Jellyfin    bool
	Note        string
	Stage       api.Stage
	Failed      bool
	Detail      string
	SubsChip    *string `gorm:"column:subs_chip"`
	Steps       string  `gorm:"column:steps"`
	LastEventID string  `gorm:"column:last_event_id"`
	// UpdatedAt is the time of the last event. Without the tag, GORM replaces it with the time of the write.
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
}

func (pipelineRow) TableName() string { return "activity_pipeline" }

const transcodeStateSQL = "json_extract(steps, '$.transcode.state')"

type notificationRow struct {
	ID        string `gorm:"primaryKey"`
	UserID    string `gorm:"column:user_id"`
	EventID   string `gorm:"column:event_id"`
	Kind      string
	Title     string
	Body      string
	Link      string
	CreatedAt time.Time
	ReadAt    *time.Time
	// AttentionKind and AttentionRef name the attention item a problem notice reports; "" for other notices.
	AttentionKind string `gorm:"column:attention_kind"`
	AttentionRef  string `gorm:"column:attention_ref"`
	ResolvedAt    *time.Time
}

func (notificationRow) TableName() string { return "activity_notifications" }

type refRow struct {
	Kind       refKind `gorm:"primaryKey"`
	Ref        string  `gorm:"primaryKey"`
	TitleID    string  `gorm:"column:title_id"`
	EpisodeIDs string  `gorm:"column:episode_ids"`
}

func (refRow) TableName() string { return "activity_refs" }

type removedTitleRow struct {
	TitleID   string `gorm:"column:title_id;primaryKey"`
	RemovedAt time.Time
}

func (removedTitleRow) TableName() string { return "activity_removed_titles" }

// Repository stores Activity's projections and implements api.Reader.
type Repository struct {
	db *db.DB
}

var _ api.Reader = (*Repository)(nil)

func NewRepository(d *db.DB) *Repository {
	return &Repository{db: d}
}

func encodeJSON(v any) (string, error) {
	encoded, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encoding %T: %w", v, err)
	}
	return string(encoded), nil
}

func encodeEpisodes(episodes []domain.EpisodeID) (string, error) {
	if len(episodes) == 0 {
		return emptyJSONList, nil
	}
	return encodeJSON(episodes)
}

func decodeEpisodes(raw string) ([]domain.EpisodeID, error) {
	episodes := []domain.EpisodeID{}
	if err := json.Unmarshal([]byte(raw), &episodes); err != nil {
		return nil, fmt.Errorf("decoding episode ids: %w", err)
	}
	return episodes, nil
}

func newTimelineRow(title domain.TitleID, e api.TimelineEntry) (timelineRow, error) {
	episodes, err := encodeEpisodes(e.Episodes)
	return timelineRow{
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

func (r timelineRow) entry() (api.TimelineEntry, error) {
	episodes, err := decodeEpisodes(r.EpisodeIDs)
	title := domain.TitleID(r.TitleID)
	return api.TimelineEntry{
		EventID: r.EventID, Type: r.Type, Severity: r.Severity, Title: &title,
		Episodes: episodes, Text: r.Text, Detail: r.Detail, At: r.At,
	}, err
}

func newHistoryRow(e api.TimelineEntry) (historyRow, error) {
	episodes, err := encodeEpisodes(e.Episodes)
	row := historyRow{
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

func (r historyRow) entry() (api.TimelineEntry, error) {
	episodes, err := decodeEpisodes(r.EpisodeIDs)
	e := api.TimelineEntry{
		EventID: r.EventID, Type: r.Type, Severity: r.Severity, TitleName: r.TitleName, Topic: r.Topic, TopicName: r.TopicName,
		Episodes: episodes, Text: r.Summary, Detail: r.Detail, At: r.At,
	}
	if r.TitleID != nil {
		title := domain.TitleID(*r.TitleID)
		e.Title = &title
	}
	return e, err
}

func (r pipelineRow) facets() (facets, error) {
	f := facets{
		Wanted: r.Wanted, Search: r.Search, Download: r.Download, DownloadID: domain.DownloadID(r.DownloadID), File: r.File,
		MediaFile: domain.MediaFileID(r.MediaFileID), Jellyfin: r.Jellyfin, Note: r.Note,
	}
	var err error
	if r.SubsChip != nil {
		f.Subs = &api.SubsChip{}
		err = json.Unmarshal([]byte(*r.SubsChip), f.Subs)
	}
	if r.Steps != "" && err == nil {
		err = json.Unmarshal([]byte(r.Steps), &f.Steps)
	}
	return f, err
}

// setFacets stores f and the stage derived from it.
func (r *pipelineRow) setFacets(f facets) error {
	r.Wanted, r.Search, r.Download, r.File = f.Wanted, f.Search, f.Download, f.File
	r.DownloadID = ""
	if f.Download == downloadActive {
		r.DownloadID = string(f.DownloadID)
	}
	r.MediaFileID, r.Jellyfin, r.Note = string(f.MediaFile), f.Jellyfin, f.Note
	stage := derive(f)
	r.Stage, r.Failed, r.Detail = stage.Stage, stage.Failed, stage.Detail
	r.SubsChip = nil
	steps, err := encodeJSON(f.Steps)
	if err != nil {
		return err
	}
	r.Steps = steps
	if f.Subs != nil {
		chip, err := encodeJSON(f.Subs)
		if err != nil {
			return err
		}
		r.SubsChip = &chip
	}
	return nil
}

func (r pipelineRow) row() (api.PipelineRow, error) {
	f, err := r.facets()
	row := api.PipelineRow{
		Title: domain.TitleID(r.TitleID), Season: r.Season, Number: r.Number, Wanted: r.Wanted, Stage: r.Stage, Failed: r.Failed,
		Detail: r.Detail, Steps: f.Steps.steps(), Subs: f.Subs, Updated: r.UpdatedAt,
	}
	if r.EpisodeID != movieEpisode {
		episode := domain.EpisodeID(r.EpisodeID)
		row.Episode = &episode
	}
	if r.DownloadID != "" {
		download := domain.DownloadID(r.DownloadID)
		row.Download = &download
	}
	return row, err
}

func (r notificationRow) notification() api.Notification {
	return api.Notification{
		ID: r.ID, Kind: r.Kind, Title: r.Title, Body: r.Body, Link: r.Link,
		CreatedAt: r.CreatedAt, Read: r.ReadAt != nil, ResolvedAt: r.ResolvedAt,
	}
}

func convert[R any, T any](rows []R, fn func(R) (T, error)) ([]T, error) {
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
func paged(q *gorm.DB, column string, p api.Page) *gorm.DB {
	if p.Before != nil {
		q = q.Where(column+" < ?", p.Before.UTC())
	}
	return q.Order(clause.OrderBy{Columns: []clause.OrderByColumn{
		{Column: clause.Column{Name: column}, Desc: true},
		{Column: clause.Column{Name: "id"}, Desc: true},
	}}).Limit(p.EffectiveLimit())
}

func (r *Repository) Timeline(ctx context.Context, title domain.TitleID, p api.Page) ([]api.TimelineEntry, error) {
	return r.timeline(ctx, title, false, p)
}

// timeline returns a title's entries, newest first; milestonesOnly leaves out the steps between milestones.
func (r *Repository) timeline(ctx context.Context, title domain.TitleID, milestonesOnly bool, p api.Page) ([]api.TimelineEntry, error) {
	q := r.db.Conn(ctx).Where("title_id = ?", title)
	if milestonesOnly {
		q = q.Where("(type IN ? OR severity = ?)", milestoneTypes, api.SeverityError)
	}
	var rows []timelineRow
	if err := paged(q, "at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return convert(rows, timelineRow.entry)
}

// History returns the history rows that match f, newest first, without hidden event types.
func (r *Repository) History(ctx context.Context, f HistoryFilter, p api.Page) ([]api.TimelineEntry, error) {
	q := r.db.Conn(ctx).Where("type NOT IN ?", hiddenHistoryTypes)
	if least := severityAtLeast(f.MinSeverity); least != nil {
		q = q.Where("severity IN ?", least)
	}
	switch f.Category {
	case "":
	case CategoryNeedsYou:
		q = q.Where("severity IN ?", severityAtLeast(needsYouSeverity))
	default:
		q = q.Where("type IN ?", categoryTypes[f.Category])
	}
	if f.Search != "" {
		pattern := likePattern(f.Search)
		q = q.Where(`(LOWER(title_name) LIKE ? ESCAPE '\' OR LOWER(topic_name) LIKE ? ESCAPE '\')`, pattern, pattern)
	}
	var rows []historyRow
	if err := paged(q, "at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return convert(rows, historyRow.entry)
}

func (r *Repository) Pipeline(ctx context.Context, title domain.TitleID) ([]api.PipelineRow, error) {
	var rows []pipelineRow
	if err := r.db.Conn(ctx).Where("title_id = ?", title).Order("season, number, episode_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	return convert(rows, pipelineRow.row)
}

// PipelineOf returns the rows of each listed title in season/number order. Titles without rows are absent.
func (r *Repository) PipelineOf(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID][]api.PipelineRow, error) {
	byTitle := map[domain.TitleID][]api.PipelineRow{}
	if len(titles) == 0 {
		return byTitle, nil
	}
	var rows []pipelineRow
	if err := r.db.Conn(ctx).Where("title_id IN ?", titles).Order("title_id, season, number, episode_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, stored := range rows {
		row, err := stored.row()
		if err != nil {
			return nil, err
		}
		byTitle[row.Title] = append(byTitle[row.Title], row)
	}
	return byTitle, nil
}

// ActivePipeline returns rows moving through the main stages or transcoding, most recently changed first.
func (r *Repository) ActivePipeline(ctx context.Context, limit int) ([]api.PipelineRow, error) {
	var rows []pipelineRow
	err := r.db.Conn(ctx).
		Where("(failed = ? AND stage IN ?) OR "+transcodeStateSQL+" = ?",
			false, []api.Stage{api.StageSearching, api.StageDownloading, api.StageImporting}, api.StepRunning).
		Order("updated_at DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return convert(rows, pipelineRow.row)
}

// RecentTitles lists titles by their most recent pipeline change, newest first.
func (r *Repository) RecentTitles(ctx context.Context, limit int) ([]domain.TitleID, error) {
	var titles []domain.TitleID
	err := r.db.Conn(ctx).Model(&pipelineRow{}).Select("title_id").Group("title_id").
		Order("MAX(updated_at) DESC, MAX(last_event_id) DESC").Limit(limit).Pluck("title_id", &titles).Error
	return titles, err
}

func (r *Repository) Notifications(ctx context.Context, user domain.UserID, unreadOnly bool, p api.Page) ([]api.Notification, error) {
	q := r.db.Conn(ctx).Where("user_id = ?", user)
	if unreadOnly {
		q = q.Where(unreadCondition)
	}
	var rows []notificationRow
	if err := paged(q, "created_at", p).Find(&rows).Error; err != nil {
		return nil, err
	}
	return convert(rows, func(n notificationRow) (api.Notification, error) { return n.notification(), nil })
}

func (r *Repository) UnreadCount(ctx context.Context, user domain.UserID) (int, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&notificationRow{}).Where("user_id = ? AND "+unreadCondition, user).Count(&count).Error
	return int(count), err
}

// insertOnce leaves a row that exists as it is, because an import can bring the same history again.
func insertOnce(tx *gorm.DB, row any) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

func (r *Repository) addTimeline(ctx context.Context, title domain.TitleID, e api.TimelineEntry) error {
	row, err := newTimelineRow(title, e)
	if err != nil {
		return err
	}
	return insertOnce(r.db.Conn(ctx), &row)
}

func (r *Repository) addHistory(ctx context.Context, e api.TimelineEntry) error {
	row, err := newHistoryRow(e)
	if err != nil {
		return err
	}
	return insertOnce(r.db.Conn(ctx), &row)
}

func (r *Repository) deleteTimeline(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&timelineRow{}).Error
}

func (r *Repository) deletePipeline(ctx context.Context, title domain.TitleID) error {
	return r.db.Conn(ctx).Where("title_id = ?", title).Delete(&pipelineRow{}).Error
}

func (r *Repository) pipelineRows(ctx context.Context, title domain.TitleID, episodes []string) ([]pipelineRow, error) {
	q := r.db.Conn(ctx).Where("title_id = ?", title)
	if episodes != nil {
		q = q.Where("episode_id IN ?", episodes)
	}
	var rows []pipelineRow
	return rows, q.Order("season, number, episode_id").Find(&rows).Error
}

func (r *Repository) pipelineRowsOfFile(ctx context.Context, file domain.MediaFileID) ([]pipelineRow, error) {
	var rows []pipelineRow
	return rows, r.db.Conn(ctx).Where("media_file_id = ?", file).Order("season, number, episode_id").Find(&rows).Error
}

func (r *Repository) pipelineRowsDownloading(ctx context.Context, download domain.DownloadID) ([]pipelineRow, error) {
	var rows []pipelineRow
	return rows, r.db.Conn(ctx).Where("download_id = ?", download).Order("season, number, episode_id").Find(&rows).Error
}

func (r *Repository) renumber(ctx context.Context, title domain.TitleID, move catalogapi.EpisodeMove) error {
	return r.db.Conn(ctx).Model(&pipelineRow{}).Where("title_id = ? AND episode_id = ?", title, move.Episode).
		Updates(map[string]any{"season": move.ToSeason, "number": move.ToNo}).Error
}

// unsettledRows are the rows waiting on a download or on a running transcode job.
func (r *Repository) unsettledRows(ctx context.Context) ([]pipelineRow, error) {
	var rows []pipelineRow
	err := r.db.Conn(ctx).
		Where("download = ? OR "+transcodeStateSQL+" = ?", downloadActive, api.StepRunning).
		Find(&rows).Error
	return rows, err
}

// savePipelineRow upserts: a movie's episode key is "", which gorm's Save would take for an unset key.
func (r *Repository) savePipelineRow(ctx context.Context, row *pipelineRow) error {
	return r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(row).Error
}

func (r *Repository) remember(ctx context.Context, kind refKind, ref string, title domain.TitleID, episodes []domain.EpisodeID) error {
	encoded, err := encodeEpisodes(episodes)
	if err != nil {
		return err
	}
	return r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&refRow{Kind: kind, Ref: ref, TitleID: string(title), EpisodeIDs: encoded}).Error
}

// lookup returns what a media file, download or search belongs to.
func (r *Repository) lookup(ctx context.Context, kind refKind, ref string) (domain.TitleID, []domain.EpisodeID, bool, error) {
	var row refRow
	err := r.db.Conn(ctx).Where("kind = ? AND ref = ?", kind, ref).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	episodes, err := decodeEpisodes(row.EpisodeIDs)
	return domain.TitleID(row.TitleID), episodes, err == nil, err
}

func (r *Repository) markRemoved(ctx context.Context, title domain.TitleID, at time.Time) error {
	return insertOnce(r.db.Conn(ctx), &removedTitleRow{TitleID: string(title), RemovedAt: at.UTC()})
}

func (r *Repository) removed(ctx context.Context, title domain.TitleID) (bool, error) {
	var count int64
	err := r.db.Conn(ctx).Model(&removedTitleRow{}).Where("title_id = ?", title).Count(&count).Error
	return count > 0, err
}

// pruneHistory deletes history rows recorded before cutoff.
func (r *Repository) pruneHistory(ctx context.Context, cutoff time.Time) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return r.db.Conn(ctx).Where("at < ?", cutoff.UTC()).Delete(&historyRow{}).Error
	})
}
