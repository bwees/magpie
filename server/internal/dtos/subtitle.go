package dtos

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// SubtitleResponse is one subtitle of a file: an embedded track or a sidecar.
type SubtitleResponse struct {
	ID       domain.SubtitleID     `json:"id"`
	Language domain.Language       `json:"language"`
	Forced   bool                  `json:"forced"`
	SDH      bool                  `json:"sdh"`
	Source   domain.SubtitleSource `json:"source"`
	// Score is the percent of the best possible score, for provider subtitles.
	Score        *int       `json:"score,omitzero"`
	Synced       bool       `json:"synced"`
	SyncOffsetMs *int64     `json:"syncOffsetMs,omitzero"`
	Path         string     `json:"path"`
	ReleaseName  string     `json:"releaseName"`
	AddedAt      time.Time  `json:"addedAt"`
	UpgradeUntil *time.Time `json:"upgradeUntil,omitzero"`
}

// CoverageResponse is one wanted track of a file, in wanted-language order.
type CoverageResponse struct {
	Language domain.Language        `json:"language"`
	Forced   bool                   `json:"forced"`
	Status   domain.CoverageStatus  `json:"status"`
	Source   *domain.SubtitleSource `json:"source,omitzero"`
	// Reason says why a missing track is missing.
	Reason        events.MissingReason `json:"reason,omitzero"`
	NextAttemptAt *time.Time           `json:"nextAttemptAt,omitzero"`
	// WaitingForQuota is true when a subtitle was found and waits for tomorrow's downloads.
	WaitingForQuota bool `json:"waitingForQuota"`
	// WaitingForWhisper is true while an agent generates the track with Whisper.
	WaitingForWhisper bool `json:"waitingForWhisper"`
}

type FileSubtitlesResponse struct {
	MediaFile domain.MediaFileID `json:"mediaFile"`
	Subtitles []SubtitleResponse `json:"subtitles"`
	Coverage  []CoverageResponse `json:"coverage"`
}

// CandidateResponse is one OpenSubtitles result for the candidate picker, best first.
type CandidateResponse struct {
	FileID          int64           `json:"fileId"`
	Language        domain.Language `json:"language"`
	ReleaseName     string          `json:"releaseName"`
	Score           int             `json:"score"`
	Points          int             `json:"points"`
	MaxPoints       int             `json:"maxPoints"`
	HashMatch       bool            `json:"hashMatch"`
	HearingImpaired bool            `json:"hearingImpaired"`
	Forced          bool            `json:"forced"`
	AITranslated    bool            `json:"aiTranslated"`
	// Acceptable is whether the automatic search would take it.
	Acceptable bool `json:"acceptable"`
}

type MediaFileByID struct {
	ID   domain.MediaFileID `path:"mediaFileId" doc:"Media file ID"`
	User domain.Principal
}

type ListCandidatesRequest struct {
	MediaFileByID
	Language domain.Language `query:"language" required:"true" doc:"ISO 639-1 language"`
	Forced   bool            `query:"forced" doc:"Forced (foreign parts only) subtitles"`
}

type DownloadSubtitleRequest struct {
	MediaFileByID
	FileID   int64           `json:"fileId"`
	Language domain.Language `json:"language"`
	Forced   bool            `json:"forced"`
}

type DeleteSubtitleRequest struct {
	ID    domain.SubtitleID `path:"subtitleId" doc:"Subtitle ID"`
	Block bool              `query:"block" doc:"Also stop searches from picking this OpenSubtitles file again for the media file"`
	User  domain.Principal
}

type SubtitleSettingsBody struct {
	WhisperEnabled    bool                `json:"whisperEnabled"`
	WhisperModel      domain.WhisperModel `json:"whisperModel"`
	AutoSync          bool                `json:"autoSync"`
	MinScoreEpisode   int                 `json:"minScoreEpisode" minimum:"50" maximum:"100"`
	MinScoreMovie     int                 `json:"minScoreMovie" minimum:"50" maximum:"100"`
	UpgradeWindowDays int                 `json:"upgradeWindowDays" minimum:"0" maximum:"30"`
	UpgradeCheckHours int                 `json:"upgradeCheckHours" minimum:"1" maximum:"24"`
}

// QuotaResponse is the OpenSubtitles quota badge.
type QuotaResponse struct {
	// Remaining is nil until OpenSubtitles first reports the quota.
	Remaining   *int       `json:"remaining"`
	ResetAt     *time.Time `json:"resetAt"`
	VIP         bool       `json:"vip"`
	PausedUntil *time.Time `json:"pausedUntil"`
	Problem     string     `json:"problem"`
}
