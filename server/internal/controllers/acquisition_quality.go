package controllers

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"
	"magpie/internal/utils/decision"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// QualityController serves Settings → Quality and the profile pickers.
type QualityController struct {
	quality *services.QualityService
	trash   *services.TrashSyncService
}

func NewQualityController(q *services.QualityService, t *services.TrashSyncService) *QualityController {
	return &QualityController{quality: q, trash: t}
}

func (c *QualityController) RegisterRoutes(r *web.Router) {
	admin, signedIn := web.Needs(domain.PermissionAdmin), web.SignedIn()
	r.Get("/acquisition/qualities", c.qualities, web.Route{Access: signedIn, ID: "listQualities", Summary: "Radarr's 30 qualities, used for movies and TV"})
	// Request dialogs and the title page of every user pick a profile.
	r.Get("/acquisition/profiles", c.listProfiles, web.Route{Access: signedIn, ID: "listProfiles", Summary: "Quality profiles ordered by name, for profile pickers"})
	r.Get("/acquisition/profiles/{id}", c.getProfile, web.Route{Access: admin, ID: "getProfile", Summary: "A profile with items, groups, sizes and format scores (admin)"})
	r.Post("/acquisition/profiles", c.createProfile, web.Route{Access: admin, ID: "createProfile", Summary: "Create a quality profile (admin)"})
	r.Post("/acquisition/profiles/from-preset", c.createFromPreset, web.Route{Access: admin, ID: "createProfileFromPreset", Summary: "Create a 720P, 1080P or 2160P resolution preset (admin)"})
	r.Put("/acquisition/profiles/{id}", c.updateProfile, web.Route{Access: admin, ID: "updateProfile", Summary: "Replace a quality profile (admin)"})
	r.Delete("/acquisition/profiles/{id}", c.deleteProfile, web.Route{Access: admin, ID: "deleteProfile", Summary: "Delete a quality profile other than the default (admin)"})

	r.Get("/acquisition/custom-formats", c.listFormats, web.Route{Access: admin, ID: "listCustomFormats", Summary: "Custom formats ordered by name (admin)"})
	r.Post("/acquisition/custom-formats", c.createFormat, web.Route{Access: admin, ID: "createCustomFormat", Summary: "Create a custom format (admin)"})
	r.Post("/acquisition/custom-formats/block-term", c.blockTerm, web.Route{Access: admin, ID: "blockTerm", Summary: "Create a format for a release-name term scored -10000 in every profile (admin)"})
	r.Put("/acquisition/custom-formats/{id}", c.updateFormat, web.Route{Access: admin, ID: "updateCustomFormat", Summary: "Replace a custom format's name and specs (admin)"})
	r.Delete("/acquisition/custom-formats/{id}", c.deleteFormat, web.Route{Access: admin, ID: "deleteCustomFormat", Summary: "Delete a custom format and its scores (admin)"})

	r.Get("/acquisition/trash/status", c.trashStatus, web.Route{Access: admin, ID: "getTrashStatus", Summary: "TRaSH sync setting and last attempt (admin)"})
	r.Post("/acquisition/trash/sync", c.syncTrash, web.Route{Access: admin, Status: http.StatusAccepted, ID: "syncTrash", Summary: "Queue a TRaSH Guides sync now (admin)"})
	r.Get("/acquisition/trash/profiles", c.trashProfiles, web.Route{Access: admin, ID: "listTrashProfiles", Summary: "TRaSH guide profiles as of the last sync (admin)"})

	r.Get("/acquisition/settings", c.settings, web.Route{Access: admin, ID: "getAcquisitionSettings", Summary: "Default profile, delay, settle window and TRaSH sync (admin)"})
	r.Put("/acquisition/settings", c.updateSettings, web.Route{Access: admin, ID: "updateAcquisitionSettings", Summary: "Change the default profile, delay, settle window and TRaSH sync (admin)"})
}

func (c *QualityController) qualities(context.Context, gusset.None) ([]dtos.QualityResponse, error) {
	qualities := c.quality.Qualities()
	out := make([]dtos.QualityResponse, 0, len(qualities))
	for _, q := range qualities {
		out = append(out, qualityResponse(q))
	}
	return out, nil
}

func (c *QualityController) listProfiles(ctx context.Context, _ gusset.None) ([]dtos.ProfileSummaryResponse, error) {
	profiles, err := c.quality.Profiles(ctx)
	out := make([]dtos.ProfileSummaryResponse, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, dtos.ProfileSummaryResponse(p))
	}
	return out, err
}

func (c *QualityController) getProfile(ctx context.Context, in dtos.ProfileByID) (dtos.ProfileResponse, error) {
	p, err := c.quality.Profile(ctx, in.ID)
	return profileResponse(p), err
}

func (c *QualityController) createProfile(ctx context.Context, in dtos.ProfileRequest) (dtos.ProfileResponse, error) {
	p, err := c.quality.CreateProfile(ctx, in.ToProfile(""))
	return profileResponse(p), err
}

func (c *QualityController) createFromPreset(ctx context.Context, in dtos.FromPresetRequest) (dtos.ProfileResponse, error) {
	p, err := c.quality.CreateFromPreset(ctx, in.Preset)
	return profileResponse(p), err
}

func (c *QualityController) updateProfile(ctx context.Context, in dtos.UpdateProfileRequest) (dtos.ProfileResponse, error) {
	p, err := c.quality.UpdateProfile(ctx, in.ToProfile(in.ID))
	return profileResponse(p), err
}

func (c *QualityController) deleteProfile(ctx context.Context, in dtos.ProfileByID) (gusset.None, error) {
	return gusset.None{}, c.quality.DeleteProfile(ctx, in.ID)
}

func (c *QualityController) listFormats(ctx context.Context, _ gusset.None) ([]dtos.CustomFormatResponse, error) {
	formats, err := c.quality.Formats(ctx)
	out := make([]dtos.CustomFormatResponse, 0, len(formats))
	for _, f := range formats {
		out = append(out, formatResponse(f))
	}
	return out, err
}

func (c *QualityController) createFormat(ctx context.Context, in dtos.CustomFormatRequest) (dtos.CustomFormatResponse, error) {
	f, err := c.quality.CreateFormat(ctx, in.ToFormat(""))
	return formatResponse(f), err
}

func (c *QualityController) updateFormat(ctx context.Context, in dtos.UpdateCustomFormatRequest) (dtos.CustomFormatResponse, error) {
	f, err := c.quality.UpdateFormat(ctx, in.ToFormat(in.ID))
	return formatResponse(f), err
}

func (c *QualityController) deleteFormat(ctx context.Context, in dtos.CustomFormatByID) (gusset.None, error) {
	return gusset.None{}, c.quality.DeleteFormat(ctx, in.ID)
}

func (c *QualityController) blockTerm(ctx context.Context, in dtos.BlockTermRequest) (dtos.CustomFormatResponse, error) {
	f, err := c.quality.BlockTerm(ctx, in.Term)
	return formatResponse(f), err
}

func (c *QualityController) trashStatus(ctx context.Context, _ gusset.None) (dtos.TrashStatusResponse, error) {
	state, err := c.trash.Status(ctx)
	if err != nil {
		return dtos.TrashStatusResponse{}, err
	}
	cfg, err := c.quality.Settings(ctx)
	return dtos.TrashStatusResponse{Enabled: cfg.TrashSyncEnabled, LastAttemptAt: state.LastAttemptAt, LastSyncedAt: state.LastSyncedAt, LastError: state.LastError}, err
}

func (c *QualityController) syncTrash(ctx context.Context, _ gusset.None) (dtos.TrashStatusResponse, error) {
	if err := c.trash.RequestSync(ctx); err != nil {
		return dtos.TrashStatusResponse{}, err
	}
	return c.trashStatus(ctx, gusset.None{})
}

func (c *QualityController) trashProfiles(ctx context.Context, _ gusset.None) ([]dtos.TrashProfileResponse, error) {
	profiles, err := c.trash.GuideProfiles(ctx)
	out := make([]dtos.TrashProfileResponse, 0, len(profiles))
	for _, g := range profiles {
		allowed := []string{}
		for _, item := range g.Profile.Items {
			if item.Allowed {
				allowed = append(allowed, item.Name)
			}
		}
		out = append(out, dtos.TrashProfileResponse{
			TrashID: g.Profile.TrashID, App: g.App, Name: g.Profile.Name, ScoreSet: g.Profile.ScoreSet,
			Cutoff: g.Profile.Cutoff, Qualities: allowed, FormatCount: len(g.Profile.Formats), SyncedAt: g.SyncedAt,
		})
	}
	return out, err
}

func (c *QualityController) settings(ctx context.Context, _ gusset.None) (dtos.AcquisitionSettingsResponse, error) {
	cfg, err := c.quality.Settings(ctx)
	return settingsResponse(cfg), err
}

func (c *QualityController) updateSettings(ctx context.Context, in dtos.AcquisitionSettingsRequest) (dtos.AcquisitionSettingsResponse, error) {
	current, err := c.quality.Settings(ctx)
	if err != nil {
		return dtos.AcquisitionSettingsResponse{}, err
	}
	cfg, err := c.quality.UpdateSettings(ctx, services.QualitySettings{
		DefaultProfile:   in.DefaultProfileID,
		DefaultDelay:     time.Duration(in.DefaultDelayMinutes) * time.Minute,
		SettleWindow:     time.Duration(in.SettleWindowSeconds) * time.Second,
		TrashSyncEnabled: in.TrashSyncEnabled,
		UpgradesEnabled:  *cmp.Or(in.UpgradesEnabled, &current.UpgradesEnabled),
	})
	return settingsResponse(cfg), err
}

func qualityResponse(q domain.Quality) dtos.QualityResponse {
	return dtos.QualityResponse{ID: q.ID, Name: q.Name, Source: q.Source, Resolution: q.Resolution}
}

func profileResponse(p domain.Profile) dtos.ProfileResponse {
	out := dtos.ProfileResponse{
		ID: p.ID, Name: p.Name, UpgradeAllowed: p.UpgradeAllowed, Preset: p.Preset,
		Items: make([]dtos.ProfileItemResponse, 0, len(p.Items)), Cutoff: p.Cutoff,
		MinFormatScore: p.MinFormatScore, CutoffFormatScore: p.CutoffFormatScore, MinUpgradeFormatScore: p.MinUpgradeFormatScore,
		PropersMode: p.PropersMode, FormatScores: make([]dtos.FormatScoreResponse, 0, len(p.FormatScores)),
		TrashProfileID: p.TrashProfileID, TrashScoreSet: p.TrashScoreSet,
	}
	for _, item := range p.Items {
		resp := dtos.ProfileItemResponse{
			Qualities: make([]dtos.QualityResponse, 0, len(item.Qualities)), Allowed: item.Allowed,
			MinMBPerMin: item.Sizes.MinMBPerMin, PreferredMBPerMin: item.Sizes.PreferredMBPerMin, MaxMBPerMin: item.Sizes.MaxMBPerMin,
		}
		if item.Group != nil {
			resp.Group = &dtos.QualityGroupResponse{ID: item.Group.ID, Name: item.Group.Name}
		}
		for _, q := range item.Qualities {
			resp.Qualities = append(resp.Qualities, qualityResponse(q))
		}
		out.Items = append(out.Items, resp)
	}
	for _, s := range p.FormatScores {
		out.FormatScores = append(out.FormatScores, dtos.FormatScoreResponse{FormatID: s.Format, Name: s.Name, Score: s.Score, UserOverride: s.UserOverride})
	}
	return out
}

func formatResponse(f decision.CustomFormat) dtos.CustomFormatResponse {
	out := dtos.CustomFormatResponse{ID: f.ID, Name: f.Name, TrashID: f.TrashID, IncludeWhenRenaming: f.IncludeWhenRenaming, Specs: make([]dtos.FormatSpecDTO, 0, len(f.Specs))}
	for _, s := range f.Specs {
		out.Specs = append(out.Specs, dtos.FormatSpecDTO(s))
	}
	return out
}

func settingsResponse(cfg services.QualitySettings) dtos.AcquisitionSettingsResponse {
	return dtos.AcquisitionSettingsResponse{
		DefaultProfileID:    cfg.DefaultProfile,
		DefaultDelayMinutes: int(cfg.DefaultDelay / time.Minute),
		SettleWindowSeconds: int(cfg.SettleWindow / time.Second),
		TrashSyncEnabled:    cfg.TrashSyncEnabled,
		UpgradesEnabled:     cfg.UpgradesEnabled,
	}
}
