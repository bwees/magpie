package dtos

import (
	"time"

	"magpie/internal/domain"
)

type DownloadViewer struct{ User domain.Principal }

type RemoveDownloadRequest struct {
	ID domain.DownloadID `path:"id"`
	// DeleteData also deletes the downloaded data.
	DeleteData bool `query:"deleteData"`
	User       domain.Principal
}

type BlocklistEntryByID struct {
	ID string `path:"id"`
}

// DownloadResponse is one row of Activity → Downloads. The live fields hold the last poll.
type DownloadResponse struct {
	ID          domain.DownloadID    `json:"id"`
	Title       domain.TitleID       `json:"title"`
	TitleName   string               `json:"titleName"`
	Episodes    []domain.EpisodeID   `json:"episodes"`
	ReleaseName string               `json:"releaseName"`
	Indexer     string               `json:"indexer"`
	InfoHash    string               `json:"infoHash"`
	Quality     domain.Quality       `json:"quality"`
	CFScore     int                  `json:"cfScore"`
	State       domain.DownloadState `json:"state"`
	Progress    float64              `json:"progress"`
	SpeedBps    int64                `json:"speedBps"`
	UploadBps   int64                `json:"uploadBps"`
	ETASeconds  int64                `json:"etaSeconds"`
	Ratio       float64              `json:"ratio"`
	SizeBytes   int64                `json:"sizeBytes"`
	SeedingMode domain.SeedingMode   `json:"seedingMode"`
	Trigger     domain.SearchTrigger `json:"trigger"`
	Override    bool                 `json:"override"`
	GrabbedAt   time.Time            `json:"grabbedAt"`
	CompletedAt *time.Time           `json:"completedAt,omitzero"`
	Search      *domain.SearchID     `json:"search,omitzero"`
}

type BlocklistEntryResponse struct {
	ID          string                 `json:"id"`
	Title       domain.TitleID         `json:"title"`
	TitleName   string                 `json:"titleName"`
	InfoHash    string                 `json:"infoHash"`
	ReleaseName string                 `json:"releaseName"`
	Indexer     string                 `json:"indexer"`
	Reason      domain.BlocklistReason `json:"reason"`
	At          time.Time              `json:"at"`
	// ExpiresAt is null for a permanent entry.
	ExpiresAt *time.Time `json:"expiresAt,omitzero"`
}

type DownloadOptionsResponse struct {
	BlockedFilesEnabled    bool     `json:"blockedFilesEnabled"`
	BlockedPatterns        []string `json:"blockedPatterns"`
	MetadataTimeoutMinutes int      `json:"metadataTimeoutMinutes"`
	StalledLimitMinutes    int      `json:"stalledLimitMinutes"`
	// SeedingMode is the global "after download" mode: SEED_UNTIL_GOALS or DONT_SEED.
	SeedingMode domain.SeedingMode `json:"seedingMode"`
	// SeedRatio and SeedDays are the global seeding goal, whichever comes first.
	SeedRatio float64 `json:"seedRatio"`
	SeedDays  int     `json:"seedDays"`
}

type DownloadOptionsRequest struct {
	BlockedFilesEnabled    bool               `json:"blockedFilesEnabled"`
	BlockedPatterns        []string           `json:"blockedPatterns"`
	MetadataTimeoutMinutes int                `json:"metadataTimeoutMinutes"`
	StalledLimitMinutes    int                `json:"stalledLimitMinutes"`
	SeedingMode            domain.SeedingMode `json:"seedingMode"`
	SeedRatio              float64            `json:"seedRatio"`
	SeedDays               int                `json:"seedDays"`
}
