package services

import (
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
)

func TestSeerrDownloadStatus(t *testing.T) {
	for _, tc := range []struct {
		state   domain.DownloadState
		torrent domain.TorrentStatus
		want    dtos.SeerrDownloadStatus
	}{
		{domain.DownloadStateAwaitingMetadata, domain.TorrentMetaDL, dtos.SeerrDownloadQueued},
		{domain.DownloadStateDownloading, domain.TorrentStoppedDL, dtos.SeerrDownloadPaused},
		{domain.DownloadStateDownloading, domain.TorrentError, dtos.SeerrDownloadWarning},
		{domain.DownloadStateStalled, domain.TorrentStalledDL, dtos.SeerrDownloadWarning},
		{domain.DownloadStateImportPendingUser, domain.TorrentUploading, dtos.SeerrDownloadCompleted},
	} {
		if got := seerrDownloadStatus(tc.state, tc.torrent); got != tc.want {
			t.Errorf("status of %s with a %s torrent = %s, want %s", tc.state, tc.torrent, got, tc.want)
		}
	}
}
