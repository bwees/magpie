package services

import (
	"context"
	"errors"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset/apperr"
)

// QueueFeeds queues one RSS read per indexer, so a slow or failing indexer holds up no other.
func (s *SearchService) QueueFeeds(ctx context.Context) error {
	indexers, err := s.acquisition.Indexers(ctx, false)
	if err != nil {
		return err
	}
	feeds := make([]ReadFeed, 0, len(indexers))
	for _, ix := range indexers {
		feeds = append(feeds, ReadFeed{Indexer: ix.ProwlarrID})
	}
	return s.jobs.EnqueueAll(ctx, feeds)
}

// SyncFeed reads one indexer's RSS feed, matches its items to wanted titles and decides them like an
// automatic search would, with the RSS-only specs.
func (s *SearchService) SyncFeed(ctx context.Context, job ReadFeed) error {
	ix, err := s.acquisition.Indexer(ctx, job.Indexer)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil || ix.Status == domain.IndexerGone {
		return err
	}
	items, err := s.prowlarr.RSS(ctx, job.Indexer, feedCategories(ix.Caps))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		s.recordHealth(ix, indexerErrorMessage(err))
		return err
	}
	s.recordHealth(ix, "")
	matches, err := s.matchFeed(ctx, items)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range matches {
		req := domain.SearchRequest{Title: m.title.ID, Trigger: domain.TriggerRSS}
		in, _, err := s.decisionInput(ctx, req)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		offers := make([]offer, 0, len(m.items))
		for _, item := range m.items {
			offers = append(offers, offer{Item: item, Indexer: ix})
		}
		errs = append(errs, s.decideBatch(ctx, req, in, offers))
	}
	return errors.Join(errs...)
}

// feedCategories asks a feed for the indexer's movie and TV categories only.
func feedCategories(caps domain.TorznabCaps) []int {
	return append(kindCategories(caps.Categories, domain.MediaKindMovie), kindCategories(caps.Categories, domain.MediaKindSeries)...)
}

type feedMatch struct {
	title domain.Title
	items []domain.TorznabItem
}

// wantedNames indexes the titles that want something by kind and cleaned name, original name and aliases.
type wantedNames map[domain.MediaKind]map[string][]domain.Title

func (s *SearchService) wantedNames(ctx context.Context) (wantedNames, error) {
	monitored := true
	titles, err := s.catalog.Titles(ctx, domain.TitleFilter{Monitored: &monitored})
	if err != nil {
		return nil, err
	}
	names := wantedNames{domain.MediaKindMovie: {}, domain.MediaKindSeries: {}}
	for _, t := range titles {
		_, wanted, err := s.catalog.Wanted(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		if !wanted {
			continue
		}
		for _, name := range append([]string{t.Name, t.OriginalName}, t.Aliases...) {
			if clean := decision.CleanTitle(name); clean != "" && !slices.ContainsFunc(names[t.Kind][clean], sameTitle(t)) {
				names[t.Kind][clean] = append(names[t.Kind][clean], t)
			}
		}
	}
	return names, nil
}

func sameTitle(t domain.Title) func(domain.Title) bool {
	return func(other domain.Title) bool { return other.ID == t.ID }
}

// matchFeed groups feed items by the wanted title their parsed name and year match. The decision engine
// then checks the episodes, monitoring and release dates.
func (s *SearchService) matchFeed(ctx context.Context, items []domain.TorznabItem) ([]feedMatch, error) {
	names, err := s.wantedNames(ctx)
	if err != nil {
		return nil, err
	}
	matches := []feedMatch{}
	for _, item := range items {
		for _, t := range names.match(item) {
			i := slices.IndexFunc(matches, func(m feedMatch) bool { return m.title.ID == t.ID })
			if i < 0 {
				matches = append(matches, feedMatch{title: t})
				i = len(matches) - 1
			}
			matches[i].items = append(matches[i].items, item)
		}
	}
	return matches, nil
}

func (n wantedNames) match(item domain.TorznabItem) []domain.Title {
	found := []domain.Title{}
	for _, kind := range feedKinds(item.Categories) {
		r, err := parse.ParseRelease(item.Title, kind)
		if err != nil {
			continue
		}
		for _, name := range append([]string{r.Title}, r.Aliases...) {
			for _, t := range n[kind][decision.CleanTitle(name)] {
				yearOff := kind == domain.MediaKindMovie && r.Year != 0 && t.Year != 0 && decision.Abs(r.Year-t.Year) > decision.YearTolerance
				if !yearOff && !slices.ContainsFunc(found, sameTitle(t)) {
					found = append(found, t)
				}
			}
		}
	}
	return found
}

// feedKinds reads an item's kind from its Newznab categories; an item without either kind may be both.
func feedKinds(categories []int) []domain.MediaKind {
	kinds := []domain.MediaKind{}
	if len(kindCategories(categories, domain.MediaKindMovie)) > 0 {
		kinds = append(kinds, domain.MediaKindMovie)
	}
	if len(kindCategories(categories, domain.MediaKindSeries)) > 0 {
		kinds = append(kinds, domain.MediaKindSeries)
	}
	if len(kinds) == 0 {
		return []domain.MediaKind{domain.MediaKindMovie, domain.MediaKindSeries}
	}
	return kinds
}
