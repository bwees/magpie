package dtos

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/utils/decision"
)

type QualityResponse struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Resolution int    `json:"resolution"`
}

type ProfileSummaryResponse struct {
	ID             domain.ProfileID     `json:"id"`
	Name           string               `json:"name"`
	UpgradeAllowed bool                 `json:"upgradeAllowed"`
	Preset         domain.QualityPreset `json:"preset,omitzero"`
	TrashProfileID string               `json:"trashProfileId,omitzero"`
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
	FormatID     domain.CustomFormatID `json:"formatId"`
	Name         string                `json:"name"`
	Score        int                   `json:"score"`
	UserOverride bool                  `json:"userOverride"`
}

type ProfileResponse struct {
	ID             domain.ProfileID      `json:"id"`
	Name           string                `json:"name"`
	UpgradeAllowed bool                  `json:"upgradeAllowed"`
	Preset         domain.QualityPreset  `json:"preset,omitzero"`
	Items          []ProfileItemResponse `json:"items"`
	// Cutoff is the index into items of the cutoff quality or group.
	Cutoff                int                   `json:"cutoff"`
	MinFormatScore        int                   `json:"minFormatScore"`
	CutoffFormatScore     int                   `json:"cutoffFormatScore"`
	MinUpgradeFormatScore int                   `json:"minUpgradeFormatScore"`
	PropersMode           domain.PropersMode    `json:"propersMode"`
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
	FormatID domain.CustomFormatID `json:"formatId"`
	Score    int                   `json:"score"`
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
	PropersMode           domain.PropersMode   `json:"propersMode"`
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
	Preset domain.QualityPreset `json:"preset"`
}

type FormatSpecDTO struct {
	Kind     domain.FormatSpecKind `json:"kind"`
	Name     string                `json:"name"`
	Negate   bool                  `json:"negate"`
	Required bool                  `json:"required"`
	Value    string                `json:"value"`
	Min      float64               `json:"min"`
	Max      float64               `json:"max"`
}

type CustomFormatResponse struct {
	ID                  domain.CustomFormatID `json:"id"`
	Name                string                `json:"name"`
	TrashID             string                `json:"trashId,omitzero"`
	IncludeWhenRenaming bool                  `json:"includeWhenRenaming"`
	Specs               []FormatSpecDTO       `json:"specs"`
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
	ID domain.CustomFormatID `path:"id"`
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
	TrashID     string          `json:"trashId"`
	App         domain.TrashApp `json:"app"`
	Name        string          `json:"name"`
	ScoreSet    string          `json:"scoreSet"`
	Cutoff      string          `json:"cutoff"`
	Qualities   []string        `json:"qualities"` // allowed items, most preferred first
	FormatCount int             `json:"formatCount"`
	SyncedAt    time.Time       `json:"syncedAt"`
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

func (r ProfileRequest) ToProfile(id domain.ProfileID) domain.Profile {
	p := domain.Profile{
		ID: id, Name: r.Name, UpgradeAllowed: r.UpgradeAllowed, Items: make([]domain.ProfileItem, 0, len(r.Items)),
		Cutoff: r.Cutoff, MinFormatScore: r.MinFormatScore, CutoffFormatScore: r.CutoffFormatScore,
		MinUpgradeFormatScore: r.MinUpgradeFormatScore, PropersMode: r.PropersMode,
		FormatScores: make([]domain.FormatScore, 0, len(r.FormatScores)),
	}
	for _, item := range r.Items {
		profileItem := domain.ProfileItem{
			Allowed: item.Allowed,
			Sizes:   domain.SizeLimits{MinMBPerMin: item.MinMBPerMin, PreferredMBPerMin: item.PreferredMBPerMin, MaxMBPerMin: item.MaxMBPerMin},
		}
		if item.GroupName != "" {
			profileItem.Group = &domain.QualityGroup{Name: item.GroupName}
		}
		for _, id := range item.QualityIDs {
			profileItem.Qualities = append(profileItem.Qualities, domain.Quality{ID: id})
		}
		p.Items = append(p.Items, profileItem)
	}
	for _, s := range r.FormatScores {
		p.FormatScores = append(p.FormatScores, domain.FormatScore{Format: s.FormatID, Score: s.Score})
	}
	return p
}

func (r CustomFormatRequest) ToFormat(id domain.CustomFormatID) decision.CustomFormat {
	f := decision.CustomFormat{ID: id, Name: r.Name, IncludeWhenRenaming: r.IncludeWhenRenaming, Specs: make([]domain.FormatSpec, 0, len(r.Specs))}
	for _, s := range r.Specs {
		f.Specs = append(f.Specs, domain.FormatSpec(s))
	}
	return f
}
