package domain

import (
	"time"
)

// Defaults and ranges from 12-settings › Downloads and 01-architecture › Background work.
const (
	DefaultMetadataTimeout = 5 * time.Minute
	MinMetadataTimeout     = time.Minute
	MaxMetadataTimeout     = time.Hour

	DefaultStalledLimit = 6 * time.Hour
	MinStalledLimit     = 30 * time.Minute
	MaxStalledLimit     = 72 * time.Hour

	// TemporaryBlockFor is how long a metadata timeout or a stall keeps a release blocklisted.
	TemporaryBlockFor = 24 * time.Hour

	ActivePollInterval = 2 * time.Second
	IdlePollInterval   = 15 * time.Second

	// RecentGrabWindow is how far back the History spec looks for grabs, as Sonarr's does.
	RecentGrabWindow = 12 * time.Hour
)
