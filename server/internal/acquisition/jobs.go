package acquisition

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/settings"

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

// key is (title, episodes, trigger): a search with the same key that is still queued isn't queued again.
func (r SearchRequest) key() string {
	episodes := make([]string, 0, len(r.Episodes))
	for _, ep := range r.Episodes {
		episodes = append(episodes, string(ep))
	}
	slices.Sort(episodes)
	return strings.Join([]string{string(r.Title), strings.Join(episodes, ","), string(r.Trigger)}, "|")
}

// SearchQueue queues the searches that run in the background: on title add, on release, from a sweep, or the
// fresh AUTO search after a rejection left nothing cached to fall back to.
type SearchQueue struct {
	repo  *Repository
	jobs  *gusset.Jobs
	clock *gusset.Clock
}

func NewSearchQueue(repo *Repository, jobs *gusset.Jobs, clock *gusset.Clock) *SearchQueue {
	return &SearchQueue{repo: repo, jobs: jobs, clock: clock}
}

// add queues a search in the transaction of ctx, unless one with its key is still queued.
func (q *SearchQueue) add(ctx context.Context, r SearchRequest, delay time.Duration) error {
	claimed, err := q.repo.claimSearchKey(ctx, r.key(), q.clock.Now().UTC().Add(delay))
	if err != nil || !claimed {
		return err
	}
	return q.jobs.Enqueue(ctx, r, gusset.EnqueueOptions{Delay: delay})
}

// spread queues searches MinSweepGap apart, so no indexer gets more than one query per IndexerQueryGap.
func (q *SearchQueue) spread(ctx context.Context, requests []SearchRequest) error {
	return q.repo.db.Write(ctx, func(ctx context.Context) error {
		for i, r := range requests {
			if err := q.add(ctx, r, time.Duration(i)*MinSweepGap); err != nil {
				return err
			}
		}
		return nil
	})
}

// runQueued frees the search's key, so the same search can be queued again while this one runs, then
// starts it. A title or episode removed since it was queued ends the job.
func (s *SearchService) runQueued(ctx context.Context, r SearchRequest) error {
	if err := s.repo.releaseSearchKey(ctx, r.key()); err != nil {
		return err
	}
	_, err := s.Start(ctx, r)
	if errors.Is(err, ErrTitleNotFound) || errors.Is(err, ErrInvalidSearch) {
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
