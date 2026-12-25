package domain

const (
	FirstGroupID = 1000

	// Sizes are MB per minute. Radarr treats 2000 as unlimited and TRaSH prefers just under it.
	PresetPreferredMBPerMin = 1999
	PresetMaxMBPerMin       = 2000

	PresetUpgradeIncrement = 1
)
