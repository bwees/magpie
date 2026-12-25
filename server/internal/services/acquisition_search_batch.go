package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/utils"
	"magpie/internal/utils/decision"

	"github.com/bwees/gusset/apperr"
)

// offer is a release listed outside a search: an RSS item or a held release.
type offer struct {
	Item    domain.TorznabItem
	Indexer domain.Indexer
}

// decideBatch decides releases that arrived without a search, such as an RSS feed's items for one title, and
// grabs the best like an automatic search. It publishes no search events; only its grabs show.
func (s *SearchService) decideBatch(ctx context.Context, req domain.SearchRequest, in *decision.DecisionInput, offers []offer) error {
	options, err := IndexerOptionsKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	st := s.newSearch(req, in, options)
	st.Quiet = true
	st.Emit = func(events.SearchResultsReceived) {}
	names := []string{}
	st.Mu.Lock()
	for _, o := range offers {
		st.Add(o.Indexer, in.DecideAll([]domain.TorznabItem{o.Item}, o.Indexer))
		if !slices.Contains(names, o.Indexer.Name) {
			names = append(names, o.Indexer.Name)
		}
	}
	st.Mu.Unlock()

	started := events.SearchStarted{Search: st.ID, Title: req.Title, Episodes: utils.NonNil(req.Episodes), Trigger: req.Trigger, Indexers: names}
	if err := s.db.Write(ctx, func(ctx context.Context) error {
		return repositories.InsertSearch(s.db.Conn(ctx), started, st.StartedAt)
	}); err != nil {
		st.Cancel()
		return err
	}
	s.keep(st, options)
	s.follow(st, st.StepNow())
	return nil
}

// ReviewPending grabs the best held release for each item whose oldest held release has waited out the delay.
func (s *SearchService) ReviewPending(ctx context.Context) error {
	held, err := s.acquisition.PendingReleases(ctx, "")
	if err != nil {
		return err
	}
	delay, err := repositories.DefaultDelayKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	titles := []domain.TitleID{}
	byTitle := map[domain.TitleID][]domain.PendingRelease{}
	for _, p := range held {
		if _, seen := byTitle[p.Title]; !seen {
			titles = append(titles, p.Title)
		}
		byTitle[p.Title] = append(byTitle[p.Title], p)
	}
	var errs []error
	for _, title := range titles {
		if batch := dueBatch(byTitle[title], delay.Std(), s.clock.Now()); len(batch) > 0 {
			errs = append(errs, s.grabPending(ctx, title, batch))
		}
	}
	return errors.Join(errs...)
}

// dueBatch is every held release covering an item whose delay passed, so the best of them wins.
func dueBatch(held []domain.PendingRelease, delay time.Duration, now time.Time) []domain.PendingRelease {
	due := repositories.ItemSet{}
	for _, p := range held {
		if !p.PublishAt.Add(delay).After(now) {
			due.Add(p.Episodes)
		}
	}
	return slices.DeleteFunc(slices.Clone(held), func(p domain.PendingRelease) bool { return !due.Overlaps(p.Episodes) })
}

// grabPending takes a batch out of the pending queue and decides it again, without the delay.
func (s *SearchService) grabPending(ctx context.Context, title domain.TitleID, batch []domain.PendingRelease) error {
	ids := make([]string, 0, len(batch))
	for _, p := range batch {
		ids = append(ids, p.ID)
	}
	if err := s.db.Write(ctx, func(ctx context.Context) error { return repositories.DeletePending(s.db.Conn(ctx), ids) }); err != nil {
		return err
	}
	req := domain.SearchRequest{Title: title, Trigger: batch[0].Trigger}
	in, _, err := s.decisionInput(ctx, req)
	if errors.Is(err, domain.ErrTitleNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	in.Delay, in.Pending = 0, nil
	offers := make([]offer, 0, len(batch))
	for _, p := range batch {
		ix, err := s.acquisition.Indexer(ctx, p.IndexerID)
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		offers = append(offers, offer{Item: p.Release, Indexer: ix})
	}
	return s.decideBatch(ctx, req, in, offers)
}
