package models

import (
	"encoding/json"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

type FileRow struct {
	MediaFileID domain.MediaFileID `gorm:"primaryKey"`
	TitleID     domain.TitleID
	// EpisodeIDs are the episodes the file holds; empty for a movie.
	EpisodeIDs []domain.EpisodeID `gorm:"serializer:json"`
	// Settled is false while any wanted track is in progress; CoverageSettled flips it back.
	Settled    bool
	ImportedAt time.Time
}

func (FileRow) TableName() string { return "subtitles_files" }

type SubtitleRow struct {
	ID             domain.SubtitleID `gorm:"primaryKey"`
	MediaFileID    domain.MediaFileID
	Language       domain.Language
	Forced         bool
	SDH            bool `gorm:"column:sdh"`
	Source         domain.SubtitleSource
	StreamIndex    *int
	ProviderFileID *int64
	ReleaseName    string
	Score          *int
	MaxScore       *int
	Synced         bool
	SyncOffsetMs   *int64
	Path           string
	AddedAt        time.Time
	UpgradeUntil   *time.Time
	// JobID is the Whisper job that wrote a WHISPER subtitle.
	JobID *domain.JobID
}

func (SubtitleRow) TableName() string { return "subtitles_subtitles" }

func (r SubtitleRow) StoredScore() (domain.SubtitleScore, bool) {
	if r.Score == nil || r.MaxScore == nil {
		return domain.SubtitleScore{}, false
	}
	return domain.SubtitleScore{Points: *r.Score, Max: *r.MaxScore}, true
}

func (r SubtitleRow) Api() domain.Subtitle {
	sub := domain.Subtitle{Language: r.Language, Forced: r.Forced, SDH: r.SDH, Source: r.Source, Synced: r.Synced, Path: r.Path}
	if s, ok := r.StoredScore(); ok {
		pct := s.Percent()
		sub.Score = &pct
	}
	return sub
}

type WantedRow struct {
	MediaFileID     domain.MediaFileID `gorm:"primaryKey"`
	Language        domain.Language    `gorm:"primaryKey"`
	Forced          bool               `gorm:"primaryKey"`
	HearingImpaired bool
	Position        int
	Status          domain.WantedStatus
	Source          *domain.SubtitleSource
	Reason          events.MissingReason
	Priority        domain.WantedPriority
	NextAttemptAt   *time.Time
	// Candidate is an accepted subtitle waiting for download quota, as JSON.
	Candidate *string
	CreatedAt time.Time
	// WhisperAttempts is how many Whisper jobs this track asked for since it was last reopened.
	WhisperAttempts int
}

func (WantedRow) TableName() string { return "subtitles_wanted" }

func (r *WantedRow) SetCandidate(p domain.PendingDownload) error {
	encoded, err := json.Marshal(p)
	if err != nil {
		return err
	}
	s := string(encoded)
	r.Candidate = &s
	return nil
}

func (r WantedRow) PendingDownload() (domain.PendingDownload, bool, error) {
	if r.Candidate == nil {
		return domain.PendingDownload{}, false, nil
	}
	var p domain.PendingDownload
	err := json.Unmarshal([]byte(*r.Candidate), &p)
	return p, err == nil, err
}

type BlockRow struct {
	MediaFileID    domain.MediaFileID `gorm:"primaryKey"`
	ProviderFileID int64              `gorm:"primaryKey"`
}

func (BlockRow) TableName() string { return "subtitles_blocklist" }

type SubtitleSessionRow struct {
	ID                 int `gorm:"primaryKey"`
	DownloadsRemaining *int
	ResetAt            *time.Time
	VIP                bool `gorm:"column:vip"`
	TokenExpiresAt     *time.Time
	// PausedUntil stops OpenSubtitles calls after a rejected login.
	PausedUntil *time.Time
	Problem     string
}

func (SubtitleSessionRow) TableName() string { return "subtitles_opensubtitles_session" }

// QuotaLeft reports whether a download may be tried now, and if not, when it may.
func (s SubtitleSessionRow) QuotaLeft(now time.Time) (bool, time.Time) {
	if s.DownloadsRemaining == nil || *s.DownloadsRemaining > 0 || s.ResetAt == nil || !now.Before(*s.ResetAt) {
		return true, time.Time{}
	}
	return false, *s.ResetAt
}

// Paused reports whether OpenSubtitles calls are on hold after a rejected login.
func (s SubtitleSessionRow) Paused(now time.Time) (bool, time.Time) {
	if s.PausedUntil == nil || !now.Before(*s.PausedUntil) {
		return false, time.Time{}
	}
	return true, *s.PausedUntil
}

func (r *WantedRow) Satisfy(source domain.SubtitleSource) {
	r.Status, r.Source, r.Reason, r.NextAttemptAt, r.Candidate = domain.WantedStatusSatisfied, &source, "", nil, nil
}

// Reopen queues the track for a search now.
func (r *WantedRow) Reopen(priority domain.WantedPriority) {
	r.Status, r.Source, r.Reason, r.NextAttemptAt, r.Candidate, r.Priority = domain.WantedStatusPending, nil, "", nil, nil, priority
	r.WhisperAttempts = 0
}

func (r WantedRow) Track() domain.WantedTrack {
	return domain.WantedTrack{Language: r.Language, Forced: r.Forced, HearingImpairedOK: r.HearingImpaired}
}
