package repositories

import (
	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"
)

// Quality settings. Search, RSS and delay slices read DefaultDelayKey and SettleWindowKey.
var (
	DefaultProfileKey   = settings.NewKey(owner.Acquisition, "defaultProfile", domain.ProfileID(""))
	DefaultDelayKey     = settings.NewKey(owner.Acquisition, "defaultDelay", settings.Duration(domain.MinDefaultDelay))
	SettleWindowKey     = settings.NewKey(owner.Acquisition, "settleWindow", settings.Duration(domain.DefaultSettleWindow))
	TrashSyncEnabledKey = settings.NewKey(owner.Acquisition, "trashSyncEnabled", true)
	UpgradesEnabledKey  = settings.NewKey(owner.Acquisition, "upgradesEnabled", true)

	TrashSyncStateKey = settings.NewKey(owner.Acquisition, "trashSyncState", domain.TrashSyncState{})
	PresetsSeededKey  = settings.NewKey(owner.Acquisition, "presetsSeeded", false)
)
