package models

import (
	"encoding/json"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/skudra-go/ant"
)

type FileRow struct {
	MediaFileID domain.MediaFileID
	TitleID     domain.TitleID
	// EpisodeIDs are the episodes the file holds; empty for a movie.
	EpisodeIDs ant.JSON[[]domain.EpisodeID]
	// Settled is false while any wanted track is in progress; CoverageSettled flips it back.
	Settled    bool
	ImportedAt time.Time
}

func (FileRow) Configure(b *ant.ModelBuilder[FileRow]) {
	b.Table("subtitles_files")
	b.Key(&SubtitleFiles.MediaFileID)
	b.Index(&SubtitleFiles.TitleID).And(&SubtitleFiles.MediaFileID).Name("subtitles_files_title")
	b.Check("subtitles_files_episode_ids_check", "json_valid(episode_ids)")
}

type SubtitleRow struct {
	ID             domain.SubtitleID
	MediaFileID    domain.MediaFileID
	Language       domain.Language
	Forced         bool
	SDH            bool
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

func (SubtitleRow) Configure(b *ant.ModelBuilder[SubtitleRow]) {
	b.Table("subtitles_subtitles")
	b.Index(&Subtitles.MediaFileID).Name("subtitles_subtitles_file")
	b.Index(&Subtitles.JobID).Name("subtitles_subtitles_job")
	b.Index(&Subtitles.Path).Name("subtitles_subtitles_path")
	b.Index(&Subtitles.UpgradeUntil).Name("subtitles_subtitles_upgrade")
}

func (r SubtitleRow) StoredScore() (domain.SubtitleScore, bool) {
	if r.Score == nil || r.MaxScore == nil {
		return domain.SubtitleScore{}, false
	}
	return domain.SubtitleScore{Points: *r.Score, Max: *r.MaxScore}, true
}

type WantedRow struct {
	MediaFileID     domain.MediaFileID
	Language        domain.Language
	Forced          bool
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

func (WantedRow) Configure(b *ant.ModelBuilder[WantedRow]) {
	b.Table("subtitles_wanted")
	b.CompositeKey(ant.F(&WantedTracks.MediaFileID), ant.F(&WantedTracks.Language), ant.F(&WantedTracks.Forced))
	b.NoTimestamps()
	b.Index(&WantedTracks.Status).And(&WantedTracks.NextAttemptAt).Name("subtitles_wanted_due")
}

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
	MediaFileID    domain.MediaFileID
	ProviderFileID int64
}

func (BlockRow) Configure(b *ant.ModelBuilder[BlockRow]) {
	b.Table("subtitles_blocklist")
	b.CompositeKey(ant.F(&SubtitleBlocks.MediaFileID), ant.F(&SubtitleBlocks.ProviderFileID))
}

type SubtitleSessionRow struct {
	ID                 int
	DownloadsRemaining *int
	ResetAt            *time.Time
	VIP                bool
	TokenExpiresAt     *time.Time
	// PausedUntil stops OpenSubtitles calls after a rejected login.
	PausedUntil *time.Time
	Problem     string
}

func (SubtitleSessionRow) Configure(b *ant.ModelBuilder[SubtitleSessionRow]) {
	b.Table("subtitles_opensubtitles_session")
	b.Key(&SubtitleSessions.ID).NotGenerated()
	b.Check("subtitles_opensubtitles_session_id_check", "id = 1")
}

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
