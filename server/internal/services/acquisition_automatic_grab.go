package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/utils/decision"
)

// Settle runs a search's automatic grab: the best accepted release first, then the best for each item no
// grab covers yet, each through the blocked-file check and its fallback. Releases waiting only on the delay
// go to the pending queue. An ended season that accepted nothing is searched again episode by episode. The
// search then completes, if every indexer answered.
func (s *DownloadService) Settle(ctx context.Context, job SettleSearch) error {
	st, err := s.searches.Find(job.Search)
	if errors.Is(err, domain.ErrSearchNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.IsCancelled() {
		return s.finishSettle(ctx, st, false)
	}
	if err := s.CheckClient(ctx); err != nil {
		return err
	}
	held, err := s.grabAndHold(ctx, st)
	if err != nil {
		return err
	}
	if err := s.searchEpisodesInstead(ctx, st, held); err != nil {
		return err
	}
	return s.finishSettle(ctx, st, held)
}

func (s *DownloadService) grabAndHold(ctx context.Context, st *providers.ActiveSearch) (bool, error) {
	defer s.lockTitle(st.Input.Title.ID)()
	covered, err := s.grabEachItem(ctx, st)
	if err != nil {
		return false, err
	}
	return s.hold(ctx, st, covered)
}

// searchEpisodesInstead queues a search per episode, MinSweepGap apart, when a grabbing search of a whole
// season that has ended accepted nothing: such a search wants a pack, and an old season's pack is often
// missing or below the profile's size floor.
func (s *DownloadService) searchEpisodesInstead(ctx context.Context, st *providers.ActiveSearch, held bool) error {
	in := st.Input
	season, whole := in.SearchedSeason()
	if held || !whole || len(in.Searched) <= 1 || !in.SeasonAired(season) ||
		!decision.GrabbingSearches.Has(st.Trigger) || st.IsCancelled() || st.AcceptedAny() {
		return nil
	}
	requests := make([]domain.SearchRequest, 0, len(in.Searched))
	for _, ep := range in.Searched {
		requests = append(requests, domain.SearchRequest{Title: in.Title.ID, Episodes: []domain.EpisodeID{ep.ID}, Trigger: st.Trigger, Removed: in.Removed})
	}
	return s.queue.Spread(context.WithoutCancel(ctx), requests)
}

func (s *DownloadService) finishSettle(ctx context.Context, st *providers.ActiveSearch, held bool) error {
	if step := st.FinishSettle(held); step.Completed {
		return recordCompletion(context.WithoutCancel(ctx), s.db, s.events, st, step.Done, s.clock.Now().UTC())
	}
	return nil
}

func (s *DownloadService) grabEachItem(ctx context.Context, st *providers.ActiveSearch) (repositories.ItemSet, error) {
	cfg, err := s.grabSettings(ctx)
	if err != nil {
		return nil, err
	}
	covered := repositories.ItemSet{}
	uncovered := func(d decision.DecidedRelease) bool { return !covered.Overlaps(acquisitionEpisodeIDs(d.Candidate)) }
	for !st.IsCancelled() {
		out := grabOutcome{search: st}
		s.fallbackWhere(ctx, &out, cfg, uncovered)
		if out.added == nil && len(out.rejections) == 0 {
			break
		}
		if err := s.commit(ctx, out); err != nil {
			return nil, err
		}
		if out.added == nil {
			break
		}
		covered.Add(out.added.Episodes)
	}
	return covered, nil
}

// hold stores the releases waiting on the delay for items no grab covers, and drops the held releases
// a grab made obsolete. It reports whether anything waits.
func (s *DownloadService) hold(ctx context.Context, st *providers.ActiveSearch, covered repositories.ItemSet) (bool, error) {
	waiting := st.HeldReleases(func(d decision.DecidedRelease) bool { return !covered.Overlaps(acquisitionEpisodeIDs(d.Candidate)) })
	now := s.clock.Now().UTC()
	held := make([]domain.PendingRelease, 0, len(waiting))
	for _, d := range waiting {
		c := d.Candidate
		held = append(held, domain.PendingRelease{
			Title: st.Input.Title.ID, Episodes: acquisitionEpisodeIDs(c), IndexerID: c.Indexer.ProwlarrID, Release: c.Item,
			Trigger: st.Trigger, Reason: d.Rejections[0].Reason, PublishAt: c.Item.PublishedAt, AddedAt: now,
		})
	}
	err := s.db.Write(context.WithoutCancel(ctx), func(ctx context.Context) error {
		if len(covered) > 0 {
			if err := repositories.DropPending(s.db.Conn(ctx), st.Input.Title.ID, covered); err != nil {
				return err
			}
		}
		return repositories.HoldReleases(s.db.Conn(ctx), held)
	})
	return len(held) > 0, err
}

// RemoveTitle takes a removed title's downloads out of qBittorrent, with their data when DeleteFiles is set.
func (s *DownloadService) RemoveTitle(ctx context.Context, job RemoveTitleDownloads) error {
	downloads, err := s.acquisition.TitleDownloads(ctx, job.Title)
	if err != nil {
		return err
	}
	for _, d := range downloads {
		if d.RemovedAt != nil {
			continue
		}
		if _, err := s.Remove(ctx, d.ID, job.DeleteFiles); err != nil {
			return err
		}
	}
	return nil
}
