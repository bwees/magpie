package domain

import (
	"time"
)

const Day = 24 * time.Hour

// Defaults and ranges from 12-settings › Schedules.
const (
	DefaultRSSInterval = 15 * time.Minute
	MinRSSInterval     = 10 * time.Minute
	MaxRSSInterval     = 120 * time.Minute

	DefaultMissingSweepInterval = Day
	MinMissingSweepInterval     = Day
	MaxMissingSweepInterval     = 7 * Day

	DefaultCutoffSweepInterval = 7 * Day
	MinCutoffSweepInterval     = Day
	MaxCutoffSweepInterval     = 30 * Day

	// PendingCheckInterval is how often held releases are looked at. It isn't a setting.
	PendingCheckInterval = time.Minute

	// IndexerQueryGap is the least time between two backlog queries to one indexer.
	IndexerQueryGap = 2 * time.Second
	// MinSweepGap spaces backlog searches: a search can send an indexer an ID query and then a title query.
	MinSweepGap   = maxQueryTiers * IndexerQueryGap
	maxQueryTiers = 2
)
