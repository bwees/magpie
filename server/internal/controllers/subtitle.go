package controllers

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/utils/parse"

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

type SubtitleController struct {
	subtitles *services.SubtitleService
	gate      *providers.FileGate
}

func NewSubtitleController(s *services.SubtitleService, g *providers.FileGate) *SubtitleController {
	return &SubtitleController{subtitles: s, gate: g}
}

func (c *SubtitleController) RegisterRoutes(r *web.Router) {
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
func (c *SubtitleController) requireFile(ctx context.Context, in dtos.MediaFileByID) error {
	title, err := c.subtitles.FileTitle(ctx, in.ID)
	if err != nil {
		return err
	}
	return c.gate.Require(ctx, in.User, title)
}

func (c *SubtitleController) file(ctx context.Context, in dtos.MediaFileByID) (dtos.FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in); err != nil {
		return dtos.FileSubtitlesResponse{}, err
	}
	view, err := c.subtitles.File(ctx, in.ID)
	return fileResponse(in.ID, view), err
}

func (c *SubtitleController) search(ctx context.Context, in dtos.MediaFileByID) (dtos.FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in); err != nil {
		return dtos.FileSubtitlesResponse{}, err
	}
	view, err := c.subtitles.SearchNow(ctx, in.ID)
	return fileResponse(in.ID, view), err
}

func (c *SubtitleController) candidates(ctx context.Context, in dtos.ListCandidatesRequest) ([]dtos.CandidateResponse, error) {
	if err := c.requireFile(ctx, in.MediaFileByID); err != nil {
		return nil, err
	}
	language, ok := parse.LanguageCode(string(in.Language))
	if !ok {
		return nil, errUnknownLanguage
	}
	views, err := c.subtitles.Candidates(ctx, in.ID, language, in.Forced)
	out := make([]dtos.CandidateResponse, 0, len(views))
	for _, v := range views {
		out = append(out, dtos.CandidateResponse{
			FileID: v.FileID, Language: v.Language, ReleaseName: v.ReleaseName, Score: v.Score.Percent(),
			Points: v.Score.Points, MaxPoints: v.Score.Max, HashMatch: v.HashMatch, HearingImpaired: v.HearingImpaired,
			Forced: v.Forced, AITranslated: v.AITranslated, Acceptable: v.Acceptable,
		})
	}
	return out, err
}

func (c *SubtitleController) download(ctx context.Context, in dtos.DownloadSubtitleRequest) (dtos.FileSubtitlesResponse, error) {
	if err := c.requireFile(ctx, in.MediaFileByID); err != nil {
		return dtos.FileSubtitlesResponse{}, err
	}
	language, ok := parse.LanguageCode(string(in.Language))
	if !ok {
		return dtos.FileSubtitlesResponse{}, errUnknownLanguage
	}
	view, err := c.subtitles.Download(ctx, in.ID, language, in.Forced, in.FileID)
	return fileResponse(in.ID, view), err
}

func (c *SubtitleController) remove(ctx context.Context, in dtos.DeleteSubtitleRequest) (gusset.None, error) {
	title, err := c.subtitles.SubtitleTitle(ctx, in.ID)
	if err != nil {
		return gusset.None{}, err
	}
	if err := c.gate.Require(ctx, in.User, title); err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.subtitles.DeleteSubtitle(ctx, in.ID, services.ProviderFileChoice(in.Block))
}

func (c *SubtitleController) settings(ctx context.Context, _ gusset.None) (dtos.SubtitleSettingsBody, error) {
	cfg, err := c.subtitles.Settings(ctx)
	return settingsBody(cfg), err
}

func (c *SubtitleController) setSettings(ctx context.Context, in dtos.SubtitleSettingsBody) (dtos.SubtitleSettingsBody, error) {
	return in, c.subtitles.SetSettings(ctx, services.SubtitleSettings{
		WhisperEnabled: in.WhisperEnabled, WhisperModel: in.WhisperModel, AutoSync: in.AutoSync,
		MinScoreEpisode: in.MinScoreEpisode, MinScoreMovie: in.MinScoreMovie,
		UpgradeWindowDays:    in.UpgradeWindowDays,
		UpgradeCheckInterval: settings.Duration(time.Duration(in.UpgradeCheckHours) * time.Hour),
	})
}

func (c *SubtitleController) quota(ctx context.Context, _ gusset.None) (dtos.QuotaResponse, error) {
	q, err := c.subtitles.Quota(ctx)
	return dtos.QuotaResponse(q), err
}

func settingsBody(cfg services.SubtitleSettings) dtos.SubtitleSettingsBody {
	return dtos.SubtitleSettingsBody{
		WhisperEnabled: cfg.WhisperEnabled, WhisperModel: cfg.WhisperModel, AutoSync: cfg.AutoSync,
		MinScoreEpisode: cfg.MinScoreEpisode, MinScoreMovie: cfg.MinScoreMovie,
		UpgradeWindowDays: cfg.UpgradeWindowDays,
		UpgradeCheckHours: int(cfg.UpgradeCheckInterval.Std() / time.Hour),
	}
}

func fileResponse(id domain.MediaFileID, view services.FileView) dtos.FileSubtitlesResponse {
	out := dtos.FileSubtitlesResponse{MediaFile: id, Subtitles: []dtos.SubtitleResponse{}, Coverage: []dtos.CoverageResponse{}}
	for _, sub := range view.Subtitles {
		r := dtos.SubtitleResponse{
			ID: sub.ID, Language: sub.Language, Forced: sub.Forced, SDH: sub.SDH, Source: sub.Source,
			Synced: sub.Synced, SyncOffsetMs: sub.SyncOffsetMs, Path: sub.Path, ReleaseName: sub.ReleaseName,
			AddedAt: sub.AddedAt, UpgradeUntil: sub.UpgradeUntil,
		}
		if score, ok := sub.StoredScore(); ok {
			pct := score.Percent()
			r.Score = &pct
		}
		out.Subtitles = append(out.Subtitles, r)
	}
	for _, row := range view.Wanted {
		out.Coverage = append(out.Coverage, dtos.CoverageResponse{
			Language: row.Language, Forced: row.Forced, Status: row.Status.Coverage(), Source: row.Source,
			Reason: row.Reason, NextAttemptAt: row.NextAttemptAt, WaitingForQuota: row.Candidate != nil,
			WaitingForWhisper: row.Status == domain.WantedStatusWaitingWhisper,
		})
	}
	return out
}
