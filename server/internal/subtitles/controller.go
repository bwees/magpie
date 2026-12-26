package subtitles

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/access"
	"magpie/internal/platform/parse"
	"magpie/internal/platform/settings"
	"magpie/internal/subtitles/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

const (
	// candidatesTimeout is for a search, a login and a second search, each with a slow answer.
	candidatesTimeout = 2 * time.Minute
	// downloadTimeout also has the auto-sync, which decodes the audio of the video.
	downloadTimeout = 30 * time.Minute
)

var errUnknownLanguage = apperr.New(apperr.KindInvalid, "invalid_subtitle_request", "Pass an ISO 639-1 language")

// SubtitleResponse is one subtitle of a file: an embedded track or a sidecar.
type SubtitleResponse struct {
	ID       SubtitleID      `json:"id"`
	Language domain.Language `json:"language"`
	Forced   bool            `json:"forced"`
	SDH      bool            `json:"sdh"`
	Source   api.Source      `json:"source"`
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
	Language domain.Language    `json:"language"`
	Forced   bool               `json:"forced"`
	Status   api.CoverageStatus `json:"status"`
	Source   *api.Source        `json:"source,omitzero"`
	// Reason says why a missing track is missing.
	Reason        api.MissingReason `json:"reason,omitzero"`
	NextAttemptAt *time.Time        `json:"nextAttemptAt,omitzero"`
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
	ID    SubtitleID `path:"subtitleId" doc:"Subtitle ID"`
	Block bool       `query:"block" doc:"Also stop searches from picking this OpenSubtitles file again for the media file"`
	User  domain.Principal
}

type SubtitleSettingsBody struct {
	WhisperEnabled    bool         `json:"whisperEnabled"`
	WhisperModel      WhisperModel `json:"whisperModel"`
	AutoSync          bool         `json:"autoSync"`
	MinScoreEpisode   int          `json:"minScoreEpisode" minimum:"50" maximum:"100"`
	MinScoreMovie     int          `json:"minScoreMovie" minimum:"50" maximum:"100"`
	UpgradeWindowDays int          `json:"upgradeWindowDays" minimum:"0" maximum:"30"`
	UpgradeCheckHours int          `json:"upgradeCheckHours" minimum:"1" maximum:"24"`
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

type Controller struct {
	subtitles *Service
	gate      *access.FileGate
}

func NewController(s *Service, g *access.FileGate) *Controller {
	return &Controller{subtitles: s, gate: g}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin, manager := web.Needs(domain.PermissionAdmin), web.Needs(domain.PermissionManageFiles)
	r.Get("/subtitles/files/{mediaFileId}", c.file, web.Route{Access: manager, ID: "getFileSubtitles", Summary: "A media file's subtitles and wanted-language coverage (file managers)"})
	r.Post("/subtitles/files/{mediaFileId}/search", c.search, web.Route{Access: manager, Status: http.StatusAccepted, ID: "searchFileSubtitles", Summary: "Search the file's missing languages now, skipping the backoff (file managers)"})
	r.Get("/subtitles/files/{mediaFileId}/candidates", c.candidates, web.Route{Access: manager, Timeout: candidatesTimeout, ID: "listSubtitleCandidates", Summary: "Scored OpenSubtitles results for one language of the file, best first (file managers)"})
	r.Post("/subtitles/files/{mediaFileId}/download", c.download, web.Route{Access: manager, Status: http.StatusOK, Timeout: downloadTimeout, ID: "downloadSubtitle", Summary: "Download a candidate, sync it and store it as the file's sidecar (file managers)"})
	r.Delete("/subtitles/{subtitleId}", c.remove, web.Route{Access: manager, ID: "deleteSubtitle", Summary: "Remove a sidecar subtitle (file managers)"})
	r.Get("/subtitles/settings", c.settings, web.Route{Access: admin, ID: "getSubtitleSettings", Summary: "Whisper, auto-sync, score thresholds and the upgrade window (admin)"})
	r.Put("/subtitles/settings", c.setSettings, web.Route{Access: admin, ID: "setSubtitleSettings", Summary: "Replace the subtitle settings (admin)"})
	r.Get("/subtitles/quota", c.quota, web.Route{Access: admin, ID: "getSubtitleQuota", Summary: "OpenSubtitles downloads left today (admin)"})
}

// requireFile returns an error unless the user may manage the file's title.
func (c *Controller) requireFile(ctx context.Context, in MediaFileByID) error {
	title, err := c.subtitles.FileTitle(ctx, in.ID)
	if err != nil {
		return err
	}
	return c.gate.Require(ctx, in.User, title)
}

func (c *Controller) file(ctx context.Context, in MediaFileByID) (FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in); err != nil {
		return FileSubtitlesResponse{}, err
	}
	view, err := c.subtitles.File(ctx, in.ID)
	return fileResponse(in.ID, view), err
}

func (c *Controller) search(ctx context.Context, in MediaFileByID) (FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in); err != nil {
		return FileSubtitlesResponse{}, err
	}
	view, err := c.subtitles.SearchNow(ctx, in.ID)
	return fileResponse(in.ID, view), err
}

func (c *Controller) candidates(ctx context.Context, in ListCandidatesRequest) ([]CandidateResponse, error) {
	if err := c.requireFile(ctx, in.MediaFileByID); err != nil {
		return nil, err
	}
	language, ok := parse.LanguageCode(string(in.Language))
	if !ok {
		return nil, errUnknownLanguage
	}
	views, err := c.subtitles.Candidates(ctx, in.ID, language, in.Forced)
	out := make([]CandidateResponse, 0, len(views))
	for _, v := range views {
		out = append(out, CandidateResponse{
			FileID: v.FileID, Language: v.Language, ReleaseName: v.ReleaseName, Score: v.Score.Percent(),
			Points: v.Score.Points, MaxPoints: v.Score.Max, HashMatch: v.HashMatch, HearingImpaired: v.HearingImpaired,
			Forced: v.Forced, AITranslated: v.AITranslated, Acceptable: v.Acceptable,
		})
	}
	return out, err
}

func (c *Controller) download(ctx context.Context, in DownloadSubtitleRequest) (FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in.MediaFileByID); err != nil {
		return FileSubtitlesResponse{}, err
	}
	language, ok := parse.LanguageCode(string(in.Language))
	if !ok {
		return FileSubtitlesResponse{}, errUnknownLanguage
	}
	view, err := c.subtitles.Download(ctx, in.ID, language, in.Forced, in.FileID)
	return fileResponse(in.ID, view), err
}

func (c *Controller) remove(ctx context.Context, in DeleteSubtitleRequest) (gusset.None, error) {
	title, err := c.subtitles.SubtitleTitle(ctx, in.ID)
	if err != nil {
		return gusset.None{}, err
	}
	if err := c.gate.Require(ctx, in.User, title); err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.subtitles.DeleteSubtitle(ctx, in.ID, ProviderFileChoice(in.Block))
}

func (c *Controller) settings(ctx context.Context, _ gusset.None) (SubtitleSettingsBody, error) {
	cfg, err := c.subtitles.Settings(ctx)
	return settingsBody(cfg), err
}

func (c *Controller) setSettings(ctx context.Context, in SubtitleSettingsBody) (SubtitleSettingsBody, error) {
	return in, c.subtitles.SetSettings(ctx, Settings{
		WhisperEnabled: in.WhisperEnabled, WhisperModel: in.WhisperModel, AutoSync: in.AutoSync,
		MinScoreEpisode: in.MinScoreEpisode, MinScoreMovie: in.MinScoreMovie,
		UpgradeWindowDays:    in.UpgradeWindowDays,
		UpgradeCheckInterval: settings.Duration(time.Duration(in.UpgradeCheckHours) * time.Hour),
	})
}

func (c *Controller) quota(ctx context.Context, _ gusset.None) (QuotaResponse, error) {
	q, err := c.subtitles.Quota(ctx)
	return QuotaResponse(q), err
}

func settingsBody(cfg Settings) SubtitleSettingsBody {
	return SubtitleSettingsBody{
		WhisperEnabled: cfg.WhisperEnabled, WhisperModel: cfg.WhisperModel, AutoSync: cfg.AutoSync,
		MinScoreEpisode: cfg.MinScoreEpisode, MinScoreMovie: cfg.MinScoreMovie,
		UpgradeWindowDays: cfg.UpgradeWindowDays,
		UpgradeCheckHours: int(cfg.UpgradeCheckInterval.Std() / time.Hour),
	}
}

func fileResponse(id domain.MediaFileID, view FileView) FileSubtitlesResponse {
	out := FileSubtitlesResponse{MediaFile: id, Subtitles: []SubtitleResponse{}, Coverage: []CoverageResponse{}}
	for _, sub := range view.Subtitles {
		r := SubtitleResponse{
			ID: sub.ID, Language: sub.Language, Forced: sub.Forced, SDH: sub.SDH, Source: sub.Source,
			Synced: sub.Synced, SyncOffsetMs: sub.SyncOffsetMs, Path: sub.Path, ReleaseName: sub.ReleaseName,
			AddedAt: sub.AddedAt, UpgradeUntil: sub.UpgradeUntil,
		}
		if score, ok := sub.score(); ok {
			pct := score.Percent()
			r.Score = &pct
		}
		out.Subtitles = append(out.Subtitles, r)
	}
	for _, row := range view.Wanted {
		out.Coverage = append(out.Coverage, CoverageResponse{
			Language: row.Language, Forced: row.Forced, Status: row.Status.Coverage(), Source: row.Source,
			Reason: row.Reason, NextAttemptAt: row.NextAttemptAt, WaitingForQuota: row.Candidate != nil,
			WaitingForWhisper: row.Status == StatusWaitingWhisper,
		})
	}
	return out
}
