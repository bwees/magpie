package services

import (
	"context"
	"errors"
	"time"

	"magpie/internal/domain"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

// SettleSearch is a search's automatic grab, queued once the search settled.
type SettleSearch struct {
	Search domain.SearchID `json:"search"`
}

// ReadFeed reads one indexer's RSS feed.
type ReadFeed struct {
	Indexer int `json:"indexer"`
}

// CheckDownload acts on what the poll saw for one download: metadata, completion, failure or a timeout.
type CheckDownload struct {
	Download domain.DownloadID `json:"download"`
}

// RemoveTitleDownloads takes a removed title's downloads out of qBittorrent.
type RemoveTitleDownloads struct {
	Title       domain.TitleID `json:"title"`
	DeleteFiles bool           `json:"deleteFiles"`
}

// ReleaseImported removes a don't-seed torrent from qBittorrent once Library moved its files.
type ReleaseImported struct {
	Download domain.DownloadID `json:"download"`
}

// DropFailedImport drops a download Library couldn't import, or whose import the user removed, and grabs
// the next release.
type DropFailedImport struct {
	Download domain.DownloadID `json:"download"`
}

// RescoreFiles scores files again after a profile or custom format changed. An empty Profile rescores every file.
type RescoreFiles struct {
	Profile domain.ProfileID `json:"profile"`
}

// queueRescore is Unique, because the job reads the profiles and the formats when it runs.
func queueRescore(ctx context.Context, jobs *gusset.Jobs, job RescoreFiles) error {
	return jobs.Enqueue(ctx, job, gusset.EnqueueOptions{Unique: true})
}

// runQueued frees the search's key, so the same search can be queued again while this one runs, then
// starts it. A title or episode removed since it was queued ends the job.
func (s *SearchService) runQueued(ctx context.Context, r domain.SearchRequest) error {
	if err := s.acquisition.ReleaseSearchKey(ctx, r.Key()); err != nil {
		return err
	}
	_, err := s.Start(ctx, r)
	if errors.Is(err, domain.ErrTitleNotFound) || errors.Is(err, domain.ErrInvalidSearch) {
		return nil
	}
	return err
}

func every(interval time.Duration) string { return "@every " + interval.String() }

// everySetting is the time of a schedule that repeats after an interval in a setting. Zero pauses it.
func everySetting[T any](store *settings.Store, key settings.Key[T], interval func(T) settings.Duration) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		value, err := key.Get(ctx, store)
		if err != nil || interval(value) <= 0 {
			return "", err
		}
		return every(interval(value).Std()), nil
	}
}
