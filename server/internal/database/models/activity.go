package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

type AttentionRow struct {
	ID             string
	Kind           string
	Ref            string
	TitleID        *string
	Text           string
	Action         string
	Cause          string
	Scope          string
	Subject        string
	JobID          *string
	OpenedAt       time.Time
	OpenedEventID  string
	ClearedAt      *time.Time
	ClearedEventID *string
	SnoozedUntil   *time.Time
	DismissedAt    *time.Time
	// ProblemClearedAt tells when the problem of a dismissed item cleared.
	ProblemClearedAt *time.Time
}

func (AttentionRow) Configure(b *ant.ModelBuilder[AttentionRow]) {
	b.Table("activity_attention")
	b.Index(&AttentionItems.Kind).And(&AttentionItems.ClearedEventID).Unique().Name("activity_attention_cleared_by")
	b.Index(&AttentionItems.Kind).And(&AttentionItems.Ref).Unique().Where("cleared_at IS NULL").Name("activity_attention_open")
	b.Index(&AttentionItems.Kind).And(&AttentionItems.OpenedEventID).Unique().Name("activity_attention_opened_by")
}

type AttentionMuteRow struct {
	TitleID string
	MutedAt time.Time
}

func (AttentionMuteRow) Configure(b *ant.ModelBuilder[AttentionMuteRow]) {
	b.Table("activity_attention_mutes")
	b.Key(&AttentionMutes.TitleID)
}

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
	ID         string
	UserID     string
	Label      string
	URL        string
	Kinds      string
	CreatedAt  time.Time
	LastSentAt *time.Time
	LastError  string
}

func (NotificationURLRow) Configure(b *ant.ModelBuilder[NotificationURLRow]) {
	b.Table("activity_notification_urls")
	b.NoTimestamps()
	b.Index(&NotificationURLs.UserID).And(&NotificationURLs.CreatedAt).Name("activity_notification_urls_user")
	b.Check("activity_notification_urls_kinds_check", "json_valid(kinds)")
}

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
	ID         string
	EventID    string
	TitleID    string
	EpisodeIDs string
	Type       string
	Severity   domain.Severity
	Text       string
	Detail     string
	At         time.Time
}

func (TimelineRow) Configure(b *ant.ModelBuilder[TimelineRow]) {
	b.Table("activity_timeline")
	b.Index(&TimelineEntries.TitleID).And(&TimelineEntries.At).Name("activity_timeline_title_at")
	b.Column(&TimelineEntries.EventID).Unique()
	b.Check("activity_timeline_episode_ids_check", "json_valid(episode_ids)")
}

type HistoryRow struct {
	ID         string
	EventID    string
	Type       string
	Severity   domain.Severity
	TitleID    *string
	TitleName  string
	Topic      string
	TopicName  string
	EpisodeIDs string
	Summary    string
	Detail     string
	At         time.Time
}

func (HistoryRow) Configure(b *ant.ModelBuilder[HistoryRow]) {
	b.Table("activity_history")
	b.Index(&HistoryEntries.At).Name("activity_history_at")
	b.Column(&HistoryEntries.EventID).Unique()
	b.Check("activity_history_episode_ids_check", "json_valid(episode_ids)")
}

type PipelineRow struct {
	TitleID     string
	EpisodeID   string
	Season      int
	Number      int
	Wanted      bool
	Search      domain.SearchFacet
	Download    domain.DownloadFacet
	DownloadID  string
	File        domain.FileFacet
	MediaFileID string
	Jellyfin    bool
	Note        string
	Stage       domain.PipelineStage
	Failed      bool
	Detail      string
	SubsChip    *string
	Steps       string
	LastEventID string
	// UpdatedAt is the time of the last event.
	UpdatedAt time.Time
}

func (PipelineRow) Configure(b *ant.ModelBuilder[PipelineRow]) {
	b.Table("activity_pipeline")
	b.CompositeKey(ant.F(&PipelineRows.TitleID), ant.F(&PipelineRows.EpisodeID))
	b.NoTimestamps()
	b.Index(&PipelineRows.MediaFileID).Name("activity_pipeline_media_file")
	b.Check("activity_pipeline_subs_chip_check", "subs_chip IS NULL OR json_valid(subs_chip)")
	b.Check("activity_pipeline_steps_check", "json_valid(steps)")
}

type NotificationRow struct {
	ID        string
	UserID    string
	EventID   string
	Kind      string
	Title     string
	Body      string
	Link      string
	CreatedAt time.Time
	ReadAt    *time.Time
	// AttentionKind and AttentionRef name the attention item a problem notice reports; "" for other notices.
	AttentionKind string
	AttentionRef  string
	ResolvedAt    *time.Time
}

func (NotificationRow) Configure(b *ant.ModelBuilder[NotificationRow]) {
	b.Table("activity_notifications")
	b.NoTimestamps()
	b.Index(&Notifications.AttentionKind).And(&Notifications.AttentionRef).Name("activity_notifications_attention")
	b.Index(&Notifications.UserID).And(&Notifications.CreatedAt).Name("activity_notifications_user_created")
	b.Index(&Notifications.UserID).And(&Notifications.EventID).And(&Notifications.Kind).Unique().Name("activity_notifications_user_id_event_id_kind_key")
}

type RefRow struct {
	Kind       domain.RefKind
	Ref        string
	TitleID    string
	EpisodeIDs string
}

func (RefRow) Configure(b *ant.ModelBuilder[RefRow]) {
	b.Table("activity_refs")
	b.CompositeKey(ant.F(&EventRefs.Kind), ant.F(&EventRefs.Ref))
	b.Check("activity_refs_episode_ids_check", "json_valid(episode_ids)")
}

type RemovedTitleRow struct {
	TitleID   string
	RemovedAt time.Time
}

func (RemovedTitleRow) Configure(b *ant.ModelBuilder[RemovedTitleRow]) {
	b.Table("activity_removed_titles")
	b.Key(&RemovedTitles.TitleID)
}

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
