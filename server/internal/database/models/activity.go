package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"
)

type AttentionRow struct {
	ID             string `gorm:"primaryKey"`
	Kind           string
	Ref            string
	TitleID        *string `gorm:"column:title_id"`
	Text           string
	Action         string
	Cause          string
	Scope          string
	Subject        string
	JobID          *string `gorm:"column:job_id"`
	OpenedAt       time.Time
	OpenedEventID  string `gorm:"column:opened_event_id"`
	ClearedAt      *time.Time
	ClearedEventID *string `gorm:"column:cleared_event_id"`
	SnoozedUntil   *time.Time
	DismissedAt    *time.Time
	// ProblemClearedAt tells when the problem of a dismissed item cleared.
	ProblemClearedAt *time.Time
}

func (AttentionRow) TableName() string { return "activity_attention" }

type AttentionMuteRow struct {
	TitleID string `gorm:"column:title_id;primaryKey"`
	MutedAt time.Time
}

func (AttentionMuteRow) TableName() string { return "activity_attention_mutes" }

func (r AttentionRow) Item(muted bool) domain.AttentionItem {
	item := domain.AttentionItem{
		ID: r.ID, Kind: r.Kind, Ref: r.Ref, Text: r.Text, Action: r.Action, OpenedAt: r.OpenedAt, Cause: r.Cause,
		Scope: r.Scope, Subject: r.Subject, SnoozedUntil: r.SnoozedUntil, Muted: muted, ClearedAt: r.ClearedAt,
	}
	if r.TitleID != nil {
		title := domain.TitleID(*r.TitleID)
		item.Title = &title
	}
	if r.JobID != nil {
		job := domain.JobID(*r.JobID)
		item.Job = &job
	}
	return item
}

type NotificationURLRow struct {
	ID         string `gorm:"primaryKey"`
	UserID     string `gorm:"column:user_id"`
	Label      string
	URL        string `gorm:"column:url"`
	Kinds      string
	CreatedAt  time.Time
	LastSentAt *time.Time
	LastError  string
}

func (NotificationURLRow) TableName() string { return "activity_notification_urls" }

func (r NotificationURLRow) KindList() ([]string, error) {
	kinds := []string{}
	if err := json.Unmarshal([]byte(r.Kinds), &kinds); err != nil {
		return nil, fmt.Errorf("decoding notification kinds: %w", err)
	}
	return kinds, nil
}

func (r *NotificationURLRow) SetKinds(kinds []string) error {
	if len(kinds) == 0 {
		r.Kinds = domain.EmptyJSONList
		return nil
	}
	encoded, err := EncodeJSON(kinds)
	r.Kinds = encoded
	return err
}

type TimelineRow struct {
	ID         string `gorm:"primaryKey"`
	EventID    string `gorm:"column:event_id"`
	TitleID    string `gorm:"column:title_id"`
	EpisodeIDs string `gorm:"column:episode_ids"`
	Type       string
	Severity   domain.Severity
	Text       string
	Detail     string
	At         time.Time
}

func (TimelineRow) TableName() string { return "activity_timeline" }

type HistoryRow struct {
	ID         string          `gorm:"primaryKey"`
	EventID    string          `gorm:"column:event_id"`
	Type       string          `gorm:"column:type"`
	Severity   domain.Severity `gorm:"column:severity"`
	TitleID    *string         `gorm:"column:title_id"`
	TitleName  string          `gorm:"column:title_name"`
	Topic      string
	TopicName  string `gorm:"column:topic_name"`
	EpisodeIDs string `gorm:"column:episode_ids"`
	Summary    string `gorm:"column:summary"`
	Detail     string `gorm:"column:detail"`
	At         time.Time
}

func (HistoryRow) TableName() string { return "activity_history" }

type PipelineRow struct {
	TitleID     string `gorm:"column:title_id;primaryKey"`
	EpisodeID   string `gorm:"column:episode_id;primaryKey"`
	Season      int
	Number      int
	Wanted      bool
	Search      domain.SearchFacet
	Download    domain.DownloadFacet
	DownloadID  string `gorm:"column:download_id"`
	File        domain.FileFacet
	MediaFileID string `gorm:"column:media_file_id"`
	Jellyfin    bool
	Note        string
	Stage       domain.PipelineStage
	Failed      bool
	Detail      string
	SubsChip    *string `gorm:"column:subs_chip"`
	Steps       string  `gorm:"column:steps"`
	LastEventID string  `gorm:"column:last_event_id"`
	// UpdatedAt is the time of the last event. Without the tag, GORM replaces it with the time of the write.
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
}

func (PipelineRow) TableName() string { return "activity_pipeline" }

type NotificationRow struct {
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

func (NotificationRow) TableName() string { return "activity_notifications" }

type RefRow struct {
	Kind       domain.RefKind `gorm:"primaryKey"`
	Ref        string         `gorm:"primaryKey"`
	TitleID    string         `gorm:"column:title_id"`
	EpisodeIDs string         `gorm:"column:episode_ids"`
}

func (RefRow) TableName() string { return "activity_refs" }

type RemovedTitleRow struct {
	TitleID   string `gorm:"column:title_id;primaryKey"`
	RemovedAt time.Time
}

func (RemovedTitleRow) TableName() string { return "activity_removed_titles" }

func EncodeJSON(v any) (string, error) {
	encoded, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encoding %T: %w", v, err)
	}
	return string(encoded), nil
}

func DecodeEpisodes(raw string) ([]domain.EpisodeID, error) {
	episodes := []domain.EpisodeID{}
	if err := json.Unmarshal([]byte(raw), &episodes); err != nil {
		return nil, fmt.Errorf("decoding episode ids: %w", err)
	}
	return episodes, nil
}

func (r TimelineRow) Entry() (domain.TimelineEntry, error) {
	episodes, err := DecodeEpisodes(r.EpisodeIDs)
	title := domain.TitleID(r.TitleID)
	return domain.TimelineEntry{
		EventID: r.EventID, Type: r.Type, Severity: r.Severity, Title: &title,
		Episodes: episodes, Text: r.Text, Detail: r.Detail, At: r.At,
	}, err
}

func (r HistoryRow) Entry() (domain.TimelineEntry, error) {
	episodes, err := DecodeEpisodes(r.EpisodeIDs)
	e := domain.TimelineEntry{
		EventID: r.EventID, Type: r.Type, Severity: r.Severity, TitleName: r.TitleName, Topic: r.Topic, TopicName: r.TopicName,
		Episodes: episodes, Text: r.Summary, Detail: r.Detail, At: r.At,
	}
	if r.TitleID != nil {
		title := domain.TitleID(*r.TitleID)
		e.Title = &title
	}
	return e, err
}

func (r PipelineRow) Facets() (domain.PipelineFacets, error) {
	f := domain.PipelineFacets{
		Wanted: r.Wanted, Search: r.Search, Download: r.Download, DownloadID: domain.DownloadID(r.DownloadID), File: r.File,
		MediaFile: domain.MediaFileID(r.MediaFileID), Jellyfin: r.Jellyfin, Note: r.Note,
	}
	var err error
	if r.SubsChip != nil {
		f.Subs = &domain.SubsChip{}
		err = json.Unmarshal([]byte(*r.SubsChip), f.Subs)
	}
	if r.Steps != "" && err == nil {
		err = json.Unmarshal([]byte(r.Steps), &f.Steps)
	}
	return f, err
}

// SetFacets stores f and the stage derived from it.
func (r *PipelineRow) SetFacets(f domain.PipelineFacets) error {
	r.Wanted, r.Search, r.Download, r.File = f.Wanted, f.Search, f.Download, f.File
	r.DownloadID = ""
	if f.Download == domain.DownloadActive {
		r.DownloadID = string(f.DownloadID)
	}
	r.MediaFileID, r.Jellyfin, r.Note = string(f.MediaFile), f.Jellyfin, f.Note
	stage := domain.Derive(f)
	r.Stage, r.Failed, r.Detail = stage.Stage, stage.Failed, stage.Detail
	r.SubsChip = nil
	steps, err := EncodeJSON(f.Steps)
	if err != nil {
		return err
	}
	r.Steps = steps
	if f.Subs != nil {
		chip, err := EncodeJSON(f.Subs)
		if err != nil {
			return err
		}
		r.SubsChip = &chip
	}
	return nil
}

func (r PipelineRow) Row() (domain.PipelineRow, error) {
	f, err := r.Facets()
	row := domain.PipelineRow{
		Title: domain.TitleID(r.TitleID), Season: r.Season, Number: r.Number, Wanted: r.Wanted, Stage: r.Stage, Failed: r.Failed,
		Detail: r.Detail, Steps: f.Steps.Steps(), Subs: f.Subs, Updated: r.UpdatedAt,
	}
	if r.EpisodeID != domain.MovieEpisode {
		episode := domain.EpisodeID(r.EpisodeID)
		row.Episode = &episode
	}
	if r.DownloadID != "" {
		download := domain.DownloadID(r.DownloadID)
		row.Download = &download
	}
	return row, err
}

func (r NotificationRow) Notification() domain.Notification {
	return domain.Notification{
		ID: r.ID, Kind: r.Kind, Title: r.Title, Body: r.Body, Link: r.Link,
		CreatedAt: r.CreatedAt, Read: r.ReadAt != nil, ResolvedAt: r.ResolvedAt,
	}
}
