package dtos

import (
	"time"

	"magpie/internal/domain"
)

type WatchResponse struct {
	// Started: a Jellyfin user finished or started one of the files.
	Started      bool       `json:"started"`
	LastPlayedAt *time.Time `json:"lastPlayedAt"`
	Plays        int        `json:"plays"`
	Viewers      int        `json:"viewers"`
}

// StorageGroupResponse is a movie, a season, or a series' totals.
type StorageGroupResponse struct {
	// Season is null for a movie or a series' totals.
	Season          *int                 `json:"season"`
	Files           []domain.MediaFileID `json:"files"`
	SizeBytes       int64                `json:"sizeBytes"`
	DurationSeconds int64                `json:"durationSeconds"`
	ImportedAt      time.Time            `json:"importedAt"`
	Episodes        int                  `json:"episodes"`
	EpisodesWatched int                  `json:"episodesWatched"`
	Monitored       bool                 `json:"monitored"`
	Watch           WatchResponse        `json:"watch"`
	// Reasons are NEVER_WATCHED, STALE, FINISHED_SEASON and LARGE; empty on a series' totals.
	Reasons []domain.SuggestionReason `json:"reasons"`
	Kept    bool                      `json:"kept"`
}

type StorageTitleResponse struct {
	Title  domain.TitleID       `json:"title"`
	Name   string               `json:"name"`
	Kind   domain.MediaKind     `json:"kind"`
	Year   int                  `json:"year"`
	Totals StorageGroupResponse `json:"totals"`
	// Seasons is empty for a movie.
	Seasons []StorageGroupResponse `json:"seasons"`
}

// StorageDiskResponse is one filesystem holding root folders.
type StorageDiskResponse struct {
	Paths       []string `json:"paths"`
	TotalBytes  int64    `json:"totalBytes"`
	FreeBytes   int64    `json:"freeBytes"`
	MagpieBytes int64    `json:"magpieBytes"`
	// Error says why the size is unknown.
	Error string `json:"error"`
}

type WatchSyncResponse struct {
	Running   bool       `json:"running"`
	StartedAt *time.Time `json:"startedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	Error     string     `json:"error"`
	// PlayedPaths counts the videos Jellyfin reported started or played; MatchedPaths those that are Magpie files.
	PlayedPaths  int `json:"playedPaths"`
	MatchedPaths int `json:"matchedPaths"`
	// Trusted is false until a sync succeeded, or when no played video matched a Magpie file: then the
	// watch-based suggestions are off.
	Trusted bool `json:"trusted"`
}

type StorageThresholdsResponse struct {
	NeverWatchedDays   int     `json:"neverWatchedDays"`
	StaleDays          int     `json:"staleDays"`
	FinishedSeasonDays int     `json:"finishedSeasonDays"`
	LargeGBPerHour     float64 `json:"largeGbPerHour"`
}

// StorageThresholdsRequest tunes the suggestions; a zero turns its rule off.
type StorageThresholdsRequest struct {
	NeverWatchedDays   int     `json:"neverWatchedDays" minimum:"0"`
	StaleDays          int     `json:"staleDays" minimum:"0"`
	FinishedSeasonDays int     `json:"finishedSeasonDays" minimum:"0"`
	LargeGBPerHour     float64 `json:"largeGbPerHour" minimum:"0"`
}

type StorageResponse struct {
	Disks      []StorageDiskResponse     `json:"disks"`
	Titles     []StorageTitleResponse    `json:"titles"`
	Sync       WatchSyncResponse         `json:"sync"`
	Thresholds StorageThresholdsResponse `json:"thresholds"`
}

// StorageKeepRequest hides a movie, some seasons or a whole series from the suggestions, or shows them again.
type StorageKeepRequest struct {
	Scope domain.StorageScope `json:"scope"`
	Kept  bool                `json:"kept"`
}

type DeleteFilesRequest struct {
	Files []domain.MediaFileID `json:"files" minItems:"1"`
}
