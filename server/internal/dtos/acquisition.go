package dtos

import (
	"time"

	"magpie/internal/domain"
)

type IndexerCapsResponse struct {
	MovieSearch bool                  `json:"movieSearch"`
	MovieParams []domain.TorznabParam `json:"movieParams"`
	TVSearch    bool                  `json:"tvSearch"`
	TVParams    []domain.TorznabParam `json:"tvParams"`
	Categories  []int                 `json:"categories"`
}

type IndexerResponse struct {
	ID                int                    `json:"id"`
	Name              string                 `json:"name"`
	Privacy           domain.IndexerPrivacy  `json:"privacy"`
	Status            domain.IndexerStatus   `json:"status"`
	LastError         string                 `json:"lastError"`
	FailingSince      *time.Time             `json:"failingSince,omitzero"`
	AverageResponseMs int64                  `json:"averageResponseMs"`
	LastOKAt          *time.Time             `json:"lastOkAt,omitzero"`
	Caps              IndexerCapsResponse    `json:"caps"`
	Priority          int                    `json:"priority"`
	MinSeeders        int                    `json:"minSeeders"`
	SeedingOverride   domain.SeedingOverride `json:"seedingOverride"`
	SeedRatio         *float64               `json:"seedRatio,omitzero"`
	SeedDays          *int                   `json:"seedDays,omitzero"`
}

type IndexerListResponse struct {
	Indexers []IndexerResponse `json:"indexers"`
	// ProwlarrURL is "" when no Prowlarr connection is set up.
	ProwlarrURL string `json:"prowlarrUrl"`
	// LastSyncedAt is the latest sync attempt since the server started.
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitzero"`
	// SyncError is set when that attempt failed, e.g. Prowlarr was unreachable.
	SyncError string `json:"syncError,omitzero"`
}

// UpdateIndexerRequest replaces Magpie's settings for one indexer. Omitted seeding goals use the global goal.
type UpdateIndexerRequest struct {
	// ID is Prowlarr's.
	ID              int                    `path:"id"`
	Priority        int                    `json:"priority"`
	MinSeeders      int                    `json:"minSeeders"`
	SeedingOverride domain.SeedingOverride `json:"seedingOverride"`
	SeedRatio       *float64               `json:"seedRatio,omitzero"`
	SeedDays        *int                   `json:"seedDays,omitzero"`
}

type IndexerOptionsResponse struct {
	SyncIntervalMinutes  int `json:"syncIntervalMinutes"`
	SearchTimeoutSeconds int `json:"searchTimeoutSeconds"`
	ResultCacheMinutes   int `json:"resultCacheMinutes"`
}

type IndexerOptionsRequest struct {
	SyncIntervalMinutes  int `json:"syncIntervalMinutes"`
	SearchTimeoutSeconds int `json:"searchTimeoutSeconds"`
	ResultCacheMinutes   int `json:"resultCacheMinutes"`
}
