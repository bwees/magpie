package services

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
)

func (s *SeerrService) movieDownloads(incoming []domain.TrackedDownload) []dtos.SeerrDownload {
	var entries []dtos.SeerrDownload
	for _, download := range incoming {
		entries = append(entries, s.seerrDownload(download, dtos.SeerrMovie))
	}
	return entries
}

func (s *SeerrService) episodeDownloads(incoming []domain.TrackedDownload, episodes []domain.Episode) []dtos.SeerrDownload {
	var entries []dtos.SeerrDownload
	for _, download := range incoming {
		entry := s.seerrDownload(download, dtos.SeerrTV)
		for _, episode := range episodes {
			if slices.Contains(download.Episodes, episode.ID) {
				entry.Episode = &dtos.SeerrEpisode{SeasonNumber: episode.Season, EpisodeNumber: episode.Number, Title: episode.Name}
				entries = append(entries, entry)
			}
		}
	}
	return entries
}

// seerrDownload leaves the release name out, because Magpie does not show it to requesters.
func (s *SeerrService) seerrDownload(download domain.TrackedDownload, media dtos.SeerrMediaType) dtos.SeerrDownload {
	live, seen := s.live.Download(download.ID)
	if !seen || !slices.Contains(domain.FetchingStates, download.State) {
		live.State, live.Progress, live.ETA = download.State, download.Progress, 0
	}
	size := cmp.Or(live.SizeBytes, download.SizeBytes)
	entry := dtos.SeerrDownload{
		DownloadID: download.ID, MediaType: media, Status: seerrDownloadStatus(live.State, live.Torrent),
		Size: size, SizeLeft: int64(float64(size) * (1 - live.Progress)),
	}
	if live.ETA > 0 {
		entry.TimeLeft = seerrTimeLeft(live.ETA.Std())
	}
	return entry
}

func seerrDownloadStatus(state domain.DownloadState, torrent domain.TorrentStatus) dtos.SeerrDownloadStatus {
	switch {
	case slices.Contains(domain.FinishedStates, state):
		return dtos.SeerrDownloadCompleted
	case state == domain.DownloadStateStalled, slices.Contains(domain.FailedStatuses, torrent):
		return dtos.SeerrDownloadWarning
	case state == domain.DownloadStateAwaitingMetadata, slices.Contains(domain.WaitingStatuses, torrent):
		return dtos.SeerrDownloadQueued
	case torrent == domain.TorrentStoppedDL:
		return dtos.SeerrDownloadPaused
	default:
		return dtos.SeerrDownloadLoading
	}
}

func seerrTimeLeft(eta time.Duration) string {
	return fmt.Sprintf("%d.%s", eta/day, time.Time{}.Add(eta).Format(time.TimeOnly))
}
