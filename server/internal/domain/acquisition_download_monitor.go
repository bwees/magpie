package domain

import (
	"time"
)

var (
	FailedStatuses   = []TorrentStatus{TorrentError, TorrentMissingFiles}
	FinishedStatuses = []TorrentStatus{TorrentUploading, TorrentStalledUp, TorrentStoppedUp, TorrentQueuedUp, TorrentForcedUp}
	SeedingStatuses  = []TorrentStatus{TorrentUploading, TorrentStalledUp, TorrentQueuedUp, TorrentForcedUp}
	// WaitingStatuses are torrents qBittorrent isn't fetching yet: queued behind its active-download limit, or
	// checking data. Time in them counts toward neither the stalled limit nor the metadata timeout.
	WaitingStatuses = []TorrentStatus{TorrentQueuedDL, TorrentCheckingDL, TorrentCheckingData}
	// FinishedStates are downloads done downloading that may still seed.
	FinishedStates = []DownloadState{DownloadStateCompleted, DownloadStateImported, DownloadStateImportPendingUser}
	// FetchingStates are the downloads a progress mark times.
	FetchingStates = []DownloadState{DownloadStateAwaitingMetadata, DownloadStateDownloading}
)

// ProgressMark is when a download last moved forward or waited in qBittorrent's queue: the start of its
// stall or metadata clock.
type ProgressMark struct {
	Progress float64
	At       time.Time
}
