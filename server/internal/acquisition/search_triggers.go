package acquisition

import (
	"context"
	"errors"
	"slices"

	"magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset"
)

// searchedOnAdd are the origins whose titles are searched as soon as they are added. Scanned and migrated
// titles wait for the backlog sweeps.
var searchedOnAdd = []domain.Origin{domain.OriginRequest, domain.OriginManual}

// SearchAdded queues an AUTO search for what a newly requested or added title wants, when the setting is on.
func (s *SearchService) SearchAdded(ctx context.Context, e catalogapi.TitleAdded) error {
	if !slices.Contains(searchedOnAdd, e.Origin) {
		return nil
	}
	on, err := SearchOnAddKey.Get(ctx, s.store)
	if err != nil || !on {
		return err
	}
	return s.queueWanted(ctx, e.Title, nil)
}

// SearchReleased queues an AUTO search for items that just reached their release date.
func (s *SearchService) SearchReleased(ctx context.Context, e catalogapi.WantedReleased) error {
	return s.queueWanted(ctx, e.Title, e.Episodes)
}

// SearchMonitored searches newly monitored released items and drops the held releases of unmonitored ones.
func (s *SearchService) SearchMonitored(ctx context.Context, e catalogapi.MonitoringChanged) error {
	movieUnmonitored := e.Movie != nil && !*e.Movie
	if len(e.Removed) > 0 || movieUnmonitored {
		unmonitored := itemSet{}
		unmonitored.add(e.Removed)
		if err := dropPending(s.db.Conn(ctx), e.Title, unmonitored); err != nil {
			return err
		}
	}
	switch {
	case e.Movie != nil && *e.Movie:
		return s.queueWanted(ctx, e.Title, nil)
	case len(e.Added) > 0:
		return s.queueWanted(ctx, e.Title, e.Added)
	}
	return nil
}

// ForgetTitle stops everything for a removed title: its searches, its held releases and its downloads.
func (s *SearchService) ForgetTitle(ctx context.Context, e catalogapi.TitleRemoved) error {
	if err := dropPending(s.db.Conn(ctx), e.Title, nil); err != nil {
		return err
	}
	gusset.AfterCommit(ctx, func() { s.running.Go(func() { s.cancelTitle(e.Title) }) })
	return s.jobs.Enqueue(ctx, RemoveTitleDownloads{Title: e.Title, DeleteFiles: e.DeleteFiles})
}

func (s *SearchService) cancelTitle(title domain.TitleID) {
	for _, st := range s.searches.all() {
		if st.input.Title.ID == title {
			s.cancel(st)
		}
	}
}

// queueWanted queues one AUTO search for the title's monitored, released items, narrowed to only when it is
// set. A movie is searched when it is wanted.
func (s *SearchService) queueWanted(ctx context.Context, title domain.TitleID, only []domain.EpisodeID) error {
	episodes, wanted, err := s.catalog.Wanted(ctx, title)
	if errors.Is(err, catalogapi.ErrNotFound) || (err == nil && !wanted) {
		return nil
	}
	if err != nil {
		return err
	}
	request := SearchRequest{Title: title, Episodes: []domain.EpisodeID{}, Trigger: api.TriggerAuto}
	for _, ep := range episodes {
		if only == nil || slices.Contains(only, ep.ID) {
			request.Episodes = append(request.Episodes, ep.ID)
		}
	}
	if len(episodes) > 0 && len(request.Episodes) == 0 {
		return nil
	}
	return s.queue.add(ctx, request, 0)
}
