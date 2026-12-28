package services

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"
)

// Defaults from 12-settings › Subtitles and › Schedules.
const (
	DefaultMinScoreEpisode      = 90
	DefaultMinScoreMovie        = 70
	DefaultUpgradeWindowDays    = 7
	DefaultUpgradeCheckInterval = 6 * time.Hour
)

// SubtitleSettings are Settings → Languages & subtitles. The Whisper fields are stored for the Whisper fallback.
type SubtitleSettings struct {
	WhisperEnabled       bool                `json:"whisperEnabled"`
	WhisperModel         domain.WhisperModel `json:"whisperModel"`
	AutoSync             bool                `json:"autoSync"`
	MinScoreEpisode      int                 `json:"minScoreEpisode"`
	MinScoreMovie        int                 `json:"minScoreMovie"`
	UpgradeWindowDays    int                 `json:"upgradeWindowDays"`
	UpgradeCheckInterval settings.Duration   `json:"upgradeCheckInterval"`
}

var SubtitleSettingsKey = settings.NewKey(owner.Subtitles, "settings", SubtitleSettings{
	WhisperEnabled:       false,
	WhisperModel:         domain.WhisperModelLargeV3Turbo,
	AutoSync:             true,
	MinScoreEpisode:      DefaultMinScoreEpisode,
	MinScoreMovie:        DefaultMinScoreMovie,
	UpgradeWindowDays:    DefaultUpgradeWindowDays,
	UpgradeCheckInterval: settings.Duration(DefaultUpgradeCheckInterval),
})

// UpgradeWindow is how long a provider subtitle that isn't a near-perfect match keeps being re-searched.
func (s SubtitleSettings) UpgradeWindow() time.Duration {
	return time.Duration(s.UpgradeWindowDays) * domain.Day
}
