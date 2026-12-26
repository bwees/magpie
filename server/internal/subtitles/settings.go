package subtitles

import (
	"time"

	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"
	transcodeapi "magpie/internal/transcode/api"
)

const day = 24 * time.Hour

// Defaults from 12-settings › Subtitles and › Schedules.
const (
	DefaultMinScoreEpisode      = 90
	DefaultMinScoreMovie        = 70
	DefaultUpgradeWindowDays    = 7
	DefaultUpgradeCheckInterval = 6 * time.Hour
)

// WhisperModel is a model as whisper.cpp names it.
type WhisperModel string

func (WhisperModel) Values() []WhisperModel {
	return []WhisperModel{
		transcodeapi.WhisperModelLargeV3Turbo,
		transcodeapi.WhisperModelLargeV3,
		transcodeapi.WhisperModelMedium,
		transcodeapi.WhisperModelSmall,
	}
}

// Settings are Settings → Subtitles. The Whisper fields are stored for the Whisper fallback.
type Settings struct {
	WhisperEnabled       bool              `json:"whisperEnabled"`
	WhisperModel         WhisperModel      `json:"whisperModel"`
	AutoSync             bool              `json:"autoSync"`
	MinScoreEpisode      int               `json:"minScoreEpisode"`
	MinScoreMovie        int               `json:"minScoreMovie"`
	UpgradeWindowDays    int               `json:"upgradeWindowDays"`
	UpgradeCheckInterval settings.Duration `json:"upgradeCheckInterval"`
}

var SettingsKey = settings.NewKey(owner.Subtitles, "settings", Settings{
	WhisperEnabled:       false,
	WhisperModel:         transcodeapi.WhisperModelLargeV3Turbo,
	AutoSync:             true,
	MinScoreEpisode:      DefaultMinScoreEpisode,
	MinScoreMovie:        DefaultMinScoreMovie,
	UpgradeWindowDays:    DefaultUpgradeWindowDays,
	UpgradeCheckInterval: settings.Duration(DefaultUpgradeCheckInterval),
})

// UpgradeWindow is how long a provider subtitle that isn't a near-perfect match keeps being re-searched.
func (s Settings) UpgradeWindow() time.Duration {
	return time.Duration(s.UpgradeWindowDays) * day
}
