package services

import (
	"context"
	"time"

	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"
)

// QualitySettings are the Settings → Quality values besides profiles and formats.
type QualitySettings struct {
	DefaultProfile   domain.ProfileID
	DefaultDelay     time.Duration
	SettleWindow     time.Duration
	TrashSyncEnabled bool
	// UpgradesEnabled off stops every automatic upgrade, except for titles that allow them.
	UpgradesEnabled bool
}

// titleUpgradesEnabled reports whether automatic upgrades may replace the title's files.
func titleUpgradesEnabled(ctx context.Context, store *settings.Store, title domain.Title) (bool, error) {
	if title.AllowUpgrades {
		return true, nil
	}
	return repositories.UpgradesEnabledKey.Get(ctx, store)
}
