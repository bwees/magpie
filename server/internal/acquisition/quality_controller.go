package acquisition

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"magpie/internal/acquisition/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type QualityResponse struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Resolution int    `json:"resolution"`
}

type ProfileSummaryResponse struct {
	ID             domain.ProfileID  `json:"id"`
	Name           string            `json:"name"`
	UpgradeAllowed bool              `json:"upgradeAllowed"`
	Preset         api.QualityPreset `json:"preset,omitzero"`
	TrashProfileID string            `json:"trashProfileId,omitzero"`
}

type QualityGroupResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type ProfileItemResponse struct {
	Group             *QualityGroupResponse `json:"group,omitzero"`
	Qualities         []QualityResponse     `json:"qualities"`
	Allowed           bool                  `json:"allowed"`
	MinMBPerMin       float64               `json:"minMbPerMin"`
	PreferredMBPerMin float64               `json:"preferredMbPerMin"`
	MaxMBPerMin       float64               `json:"maxMbPerMin"`
}

type FormatScoreResponse struct {
	FormatID     api.CustomFormatID `json:"formatId"`
	Name         string             `json:"name"`
	Score        int                `json:"score"`
	UserOverride bool               `json:"userOverride"`
}

type ProfileResponse struct {
	ID             domain.ProfileID      `json:"id"`
	Name           string                `json:"name"`
	UpgradeAllowed bool                  `json:"upgradeAllowed"`
	Preset         api.QualityPreset     `json:"preset,omitzero"`
	Items          []ProfileItemResponse `json:"items"`
	// Cutoff is the index into items of the cutoff quality or group.
	Cutoff                int                   `json:"cutoff"`
	MinFormatScore        int                   `json:"minFormatScore"`
	CutoffFormatScore     int                   `json:"cutoffFormatScore"`
	MinUpgradeFormatScore int                   `json:"minUpgradeFormatScore"`
	PropersMode           api.PropersMode       `json:"propersMode"`
	FormatScores          []FormatScoreResponse `json:"formatScores"`
	TrashProfileID        string                `json:"trashProfileId,omitzero"`
	TrashScoreSet         string                `json:"trashScoreSet,omitzero"`
}

// ProfileItemRequest is one quality, or a group of equally ranked qualities when groupName is set.
type ProfileItemRequest struct {
	GroupName         string  `json:"groupName,omitzero"`
	QualityIDs        []int   `json:"qualityIds"`
	Allowed           bool    `json:"allowed"`
	MinMBPerMin       float64 `json:"minMbPerMin"`
	PreferredMBPerMin float64 `json:"preferredMbPerMin"`
	MaxMBPerMin       float64 `json:"maxMbPerMin"`
}

type FormatScoreRequest struct {
	FormatID api.CustomFormatID `json:"formatId"`
	Score    int                `json:"score"`
}

// ProfileRequest creates or replaces a profile. Items are most preferred first.
type ProfileRequest struct {
	Name                  string               `json:"name"`
	UpgradeAllowed        bool                 `json:"upgradeAllowed"`
	Items                 []ProfileItemRequest `json:"items"`
	Cutoff                int                  `json:"cutoff"`
	MinFormatScore        int                  `json:"minFormatScore"`
	CutoffFormatScore     int                  `json:"cutoffFormatScore"`
	MinUpgradeFormatScore int                  `json:"minUpgradeFormatScore"`
	PropersMode           api.PropersMode      `json:"propersMode"`
	FormatScores          []FormatScoreRequest `json:"formatScores"`
}

type UpdateProfileRequest struct {
	ProfileByID
	ProfileRequest
}

type ProfileByID struct {
	ID domain.ProfileID `path:"id"`
}

type FromPresetRequest struct {
	Preset api.QualityPreset `json:"preset"`
}

type FormatSpecDTO struct {
	Kind     api.FormatSpecKind `json:"kind"`
	Name     string             `json:"name"`
	Negate   bool               `json:"negate"`
	Required bool               `json:"required"`
	Value    string             `json:"value"`
	Min      float64            `json:"min"`
	Max      float64            `json:"max"`
}

type CustomFormatResponse struct {
	ID                  api.CustomFormatID `json:"id"`
	Name                string             `json:"name"`
	TrashID             string             `json:"trashId,omitzero"`
	IncludeWhenRenaming bool               `json:"includeWhenRenaming"`
	Specs               []FormatSpecDTO    `json:"specs"`
}

type CustomFormatRequest struct {
	Name                string          `json:"name"`
	IncludeWhenRenaming bool            `json:"includeWhenRenaming"`
	Specs               []FormatSpecDTO `json:"specs"`
}

type UpdateCustomFormatRequest struct {
	CustomFormatByID
	CustomFormatRequest
}

type CustomFormatByID struct {
	ID api.CustomFormatID `path:"id"`
}

type BlockTermRequest struct {
	Term string `json:"term"`
}

type TrashStatusResponse struct {
	Enabled       bool       `json:"enabled"`
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitzero"`
	LastSyncedAt  *time.Time `json:"lastSyncedAt,omitzero"`
	LastError     string     `json:"lastError,omitzero"`
}

type TrashProfileResponse struct {
	TrashID     string    `json:"trashId"`
	App         TrashApp  `json:"app"`
	Name        string    `json:"name"`
	ScoreSet    string    `json:"scoreSet"`
	Cutoff      string    `json:"cutoff"`
	Qualities   []string  `json:"qualities"` // allowed items, most preferred first
	FormatCount int       `json:"formatCount"`
	SyncedAt    time.Time `json:"syncedAt"`
}

type AcquisitionSettingsResponse struct {
	DefaultProfileID    domain.ProfileID `json:"defaultProfileId"`
	DefaultDelayMinutes int              `json:"defaultDelayMinutes"`
	SettleWindowSeconds int              `json:"settleWindowSeconds"`
	TrashSyncEnabled    bool             `json:"trashSyncEnabled"`
	// UpgradesEnabled off stops every automatic upgrade, except for titles that allow them.
	UpgradesEnabled bool `json:"upgradesEnabled"`
}

type AcquisitionSettingsRequest struct {
	DefaultProfileID    domain.ProfileID `json:"defaultProfileId"`
	DefaultDelayMinutes int              `json:"defaultDelayMinutes"`
	SettleWindowSeconds int              `json:"settleWindowSeconds"`
	TrashSyncEnabled    bool             `json:"trashSyncEnabled"`
	// UpgradesEnabled left out keeps the current value.
	UpgradesEnabled *bool `json:"upgradesEnabled,omitzero"`
}

// QualityController serves Settings → Quality and the profile pickers.
type QualityController struct {
	quality *QualityService
	trash   *TrashSyncService
}

func NewQualityController(q *QualityService, t *TrashSyncService) *QualityController {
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

func (c *QualityController) qualities(context.Context, gusset.None) ([]QualityResponse, error) {
	qualities := c.quality.Qualities()
	out := make([]QualityResponse, 0, len(qualities))
	for _, q := range qualities {
		out = append(out, qualityResponse(q))
	}
	return out, nil
}

func (c *QualityController) listProfiles(ctx context.Context, _ gusset.None) ([]ProfileSummaryResponse, error) {
	profiles, err := c.quality.Profiles(ctx)
	out := make([]ProfileSummaryResponse, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, ProfileSummaryResponse(p))
	}
	return out, err
}

func (c *QualityController) getProfile(ctx context.Context, in ProfileByID) (ProfileResponse, error) {
	p, err := c.quality.Profile(ctx, in.ID)
	return profileResponse(p), err
}

func (c *QualityController) createProfile(ctx context.Context, in ProfileRequest) (ProfileResponse, error) {
	p, err := c.quality.CreateProfile(ctx, in.toProfile(""))
	return profileResponse(p), err
}

func (c *QualityController) createFromPreset(ctx context.Context, in FromPresetRequest) (ProfileResponse, error) {
	p, err := c.quality.CreateFromPreset(ctx, in.Preset)
	return profileResponse(p), err
}

func (c *QualityController) updateProfile(ctx context.Context, in UpdateProfileRequest) (ProfileResponse, error) {
	p, err := c.quality.UpdateProfile(ctx, in.toProfile(in.ID))
	return profileResponse(p), err
}

func (c *QualityController) deleteProfile(ctx context.Context, in ProfileByID) (gusset.None, error) {
	return gusset.None{}, c.quality.DeleteProfile(ctx, in.ID)
}

func (c *QualityController) listFormats(ctx context.Context, _ gusset.None) ([]CustomFormatResponse, error) {
	formats, err := c.quality.Formats(ctx)
	out := make([]CustomFormatResponse, 0, len(formats))
	for _, f := range formats {
		out = append(out, formatResponse(f))
	}
	return out, err
}

func (c *QualityController) createFormat(ctx context.Context, in CustomFormatRequest) (CustomFormatResponse, error) {
	f, err := c.quality.CreateFormat(ctx, in.toFormat(""))
	return formatResponse(f), err
}

func (c *QualityController) updateFormat(ctx context.Context, in UpdateCustomFormatRequest) (CustomFormatResponse, error) {
	f, err := c.quality.UpdateFormat(ctx, in.toFormat(in.ID))
	return formatResponse(f), err
}

func (c *QualityController) deleteFormat(ctx context.Context, in CustomFormatByID) (gusset.None, error) {
	return gusset.None{}, c.quality.DeleteFormat(ctx, in.ID)
}

func (c *QualityController) blockTerm(ctx context.Context, in BlockTermRequest) (CustomFormatResponse, error) {
	f, err := c.quality.BlockTerm(ctx, in.Term)
	return formatResponse(f), err
}

func (c *QualityController) trashStatus(ctx context.Context, _ gusset.None) (TrashStatusResponse, error) {
	state, err := c.trash.Status(ctx)
	if err != nil {
		return TrashStatusResponse{}, err
	}
	cfg, err := c.quality.Settings(ctx)
	return TrashStatusResponse{Enabled: cfg.TrashSyncEnabled, LastAttemptAt: state.LastAttemptAt, LastSyncedAt: state.LastSyncedAt, LastError: state.LastError}, err
}

func (c *QualityController) syncTrash(ctx context.Context, _ gusset.None) (TrashStatusResponse, error) {
	if err := c.trash.RequestSync(ctx); err != nil {
		return TrashStatusResponse{}, err
	}
	return c.trashStatus(ctx, gusset.None{})
}

func (c *QualityController) trashProfiles(ctx context.Context, _ gusset.None) ([]TrashProfileResponse, error) {
	profiles, err := c.trash.GuideProfiles(ctx)
	out := make([]TrashProfileResponse, 0, len(profiles))
	for _, g := range profiles {
		allowed := []string{}
		for _, item := range g.Profile.Items {
			if item.Allowed {
				allowed = append(allowed, item.Name)
			}
		}
		out = append(out, TrashProfileResponse{
			TrashID: g.Profile.TrashID, App: g.App, Name: g.Profile.Name, ScoreSet: g.Profile.ScoreSet,
			Cutoff: g.Profile.Cutoff, Qualities: allowed, FormatCount: len(g.Profile.Formats), SyncedAt: g.SyncedAt,
		})
	}
	return out, err
}

func (c *QualityController) settings(ctx context.Context, _ gusset.None) (AcquisitionSettingsResponse, error) {
	cfg, err := c.quality.Settings(ctx)
	return settingsResponse(cfg), err
}

func (c *QualityController) updateSettings(ctx context.Context, in AcquisitionSettingsRequest) (AcquisitionSettingsResponse, error) {
	current, err := c.quality.Settings(ctx)
	if err != nil {
		return AcquisitionSettingsResponse{}, err
	}
	cfg, err := c.quality.UpdateSettings(ctx, QualitySettings{
		DefaultProfile:   in.DefaultProfileID,
		DefaultDelay:     time.Duration(in.DefaultDelayMinutes) * time.Minute,
		SettleWindow:     time.Duration(in.SettleWindowSeconds) * time.Second,
		TrashSyncEnabled: in.TrashSyncEnabled,
		UpgradesEnabled:  *cmp.Or(in.UpgradesEnabled, &current.UpgradesEnabled),
	})
	return settingsResponse(cfg), err
}

func qualityResponse(q domain.Quality) QualityResponse {
	return QualityResponse{ID: q.ID, Name: q.Name, Source: q.Source, Resolution: q.Resolution}
}

func profileResponse(p api.Profile) ProfileResponse {
	out := ProfileResponse{
		ID: p.ID, Name: p.Name, UpgradeAllowed: p.UpgradeAllowed, Preset: p.Preset,
		Items: make([]ProfileItemResponse, 0, len(p.Items)), Cutoff: p.Cutoff,
		MinFormatScore: p.MinFormatScore, CutoffFormatScore: p.CutoffFormatScore, MinUpgradeFormatScore: p.MinUpgradeFormatScore,
		PropersMode: p.PropersMode, FormatScores: make([]FormatScoreResponse, 0, len(p.FormatScores)),
		TrashProfileID: p.TrashProfileID, TrashScoreSet: p.TrashScoreSet,
	}
	for _, item := range p.Items {
		resp := ProfileItemResponse{
			Qualities: make([]QualityResponse, 0, len(item.Qualities)), Allowed: item.Allowed,
			MinMBPerMin: item.Sizes.MinMBPerMin, PreferredMBPerMin: item.Sizes.PreferredMBPerMin, MaxMBPerMin: item.Sizes.MaxMBPerMin,
		}
		if item.Group != nil {
			resp.Group = &QualityGroupResponse{ID: item.Group.ID, Name: item.Group.Name}
		}
		for _, q := range item.Qualities {
			resp.Qualities = append(resp.Qualities, qualityResponse(q))
		}
		out.Items = append(out.Items, resp)
	}
	for _, s := range p.FormatScores {
		out.FormatScores = append(out.FormatScores, FormatScoreResponse{FormatID: s.Format, Name: s.Name, Score: s.Score, UserOverride: s.UserOverride})
	}
	return out
}

func (r ProfileRequest) toProfile(id domain.ProfileID) api.Profile {
	p := api.Profile{
		ID: id, Name: r.Name, UpgradeAllowed: r.UpgradeAllowed, Items: make([]api.ProfileItem, 0, len(r.Items)),
		Cutoff: r.Cutoff, MinFormatScore: r.MinFormatScore, CutoffFormatScore: r.CutoffFormatScore,
		MinUpgradeFormatScore: r.MinUpgradeFormatScore, PropersMode: r.PropersMode,
		FormatScores: make([]api.FormatScore, 0, len(r.FormatScores)),
	}
	for _, item := range r.Items {
		profileItem := api.ProfileItem{
			Allowed: item.Allowed,
			Sizes:   api.SizeLimits{MinMBPerMin: item.MinMBPerMin, PreferredMBPerMin: item.PreferredMBPerMin, MaxMBPerMin: item.MaxMBPerMin},
		}
		if item.GroupName != "" {
			profileItem.Group = &api.QualityGroup{Name: item.GroupName}
		}
		for _, id := range item.QualityIDs {
			profileItem.Qualities = append(profileItem.Qualities, domain.Quality{ID: id})
		}
		p.Items = append(p.Items, profileItem)
	}
	for _, s := range r.FormatScores {
		p.FormatScores = append(p.FormatScores, api.FormatScore{Format: s.FormatID, Score: s.Score})
	}
	return p
}

func formatResponse(f CustomFormat) CustomFormatResponse {
	out := CustomFormatResponse{ID: f.ID, Name: f.Name, TrashID: f.TrashID, IncludeWhenRenaming: f.IncludeWhenRenaming, Specs: make([]FormatSpecDTO, 0, len(f.Specs))}
	for _, s := range f.Specs {
		out.Specs = append(out.Specs, FormatSpecDTO(s))
	}
	return out
}

func (r CustomFormatRequest) toFormat(id api.CustomFormatID) CustomFormat {
	f := CustomFormat{ID: id, Name: r.Name, IncludeWhenRenaming: r.IncludeWhenRenaming, Specs: make([]api.FormatSpec, 0, len(r.Specs))}
	for _, s := range r.Specs {
		f.Specs = append(f.Specs, api.FormatSpec(s))
	}
	return f
}

func settingsResponse(cfg QualitySettings) AcquisitionSettingsResponse {
	return AcquisitionSettingsResponse{
		DefaultProfileID:    cfg.DefaultProfile,
		DefaultDelayMinutes: int(cfg.DefaultDelay / time.Minute),
		SettleWindowSeconds: int(cfg.SettleWindow / time.Second),
		TrashSyncEnabled:    cfg.TrashSyncEnabled,
		UpgradesEnabled:     cfg.UpgradesEnabled,
	}
}
