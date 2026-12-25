package acquisition

import (
	"context"
	"slices"

	"magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
)

// wantedTitle is a monitored title with what it wants and the files it has.
type wantedTitle struct {
	title    catalogapi.Title
	episodes []catalogapi.Episode // empty for a movie
	files    []libraryapi.MediaFile
}

// sweepPick returns the wanted episodes to search, or for a movie whether to search it.
type sweepPick func(ctx context.Context, w wantedTitle) (episodes []catalogapi.Episode, movie bool, err error)

// SweepMissing queues an AUTO search for every wanted movie and episode without a file, one per season.
func (s *SearchService) SweepMissing(ctx context.Context) error {
	return s.sweep(ctx, func(_ context.Context, w wantedTitle) ([]catalogapi.Episode, bool, error) {
		withFile := map[domain.EpisodeID]bool{}
		for _, f := range w.files {
			for _, ref := range f.Episodes {
				withFile[ref.Episode] = true
			}
		}
		missing := slices.DeleteFunc(slices.Clone(w.episodes), func(ep catalogapi.Episode) bool { return withFile[ep.ID] })
		return missing, len(w.files) == 0, nil
	})
}

// SweepCutoffUnmet queues an AUTO search for every wanted item whose file is below its profile's cutoff and
// may still be upgraded, whether it was downloaded, scanned or migrated.
func (s *SearchService) SweepCutoffUnmet(ctx context.Context) error {
	return s.sweep(ctx, func(ctx context.Context, w wantedTitle) ([]catalogapi.Episode, bool, error) {
		upgrades, err := titleUpgradesEnabled(ctx, s.store, w.title)
		if err != nil || !upgrades {
			return nil, false, err
		}
		below, err := upgradableFileScores(s.db.Conn(ctx), w.title.ID)
		if err != nil {
			return nil, false, err
		}
		unmet := map[domain.EpisodeID]bool{}
		for _, f := range below {
			for _, ep := range f.Episodes {
				unmet[ep] = true
			}
		}
		episodes := slices.DeleteFunc(slices.Clone(w.episodes), func(ep catalogapi.Episode) bool { return !unmet[ep.ID] })
		return episodes, len(below) > 0, nil
	})
}

func (s *SearchService) sweep(ctx context.Context, pick sweepPick) error {
	monitored := true
	titles, err := s.catalog.Titles(ctx, catalogapi.TitleFilter{Monitored: &monitored})
	if err != nil {
		return err
	}
	requests := []SearchRequest{}
	for _, t := range titles {
		episodes, wanted, err := s.catalog.Wanted(ctx, t.ID)
		if err != nil {
			return err
		}
		if !wanted {
			continue
		}
		files, err := s.library.FilesForTitle(ctx, t.ID)
		if err != nil {
			return err
		}
		picked, movie, err := pick(ctx, wantedTitle{title: t, episodes: episodes, files: files})
		if err != nil {
			return err
		}
		if t.Kind == domain.MediaKindSeries {
			requests = append(requests, seasonSearches(t.ID, picked)...)
		} else if movie {
			requests = append(requests, SearchRequest{Title: t.ID, Trigger: api.TriggerAuto})
		}
	}
	return s.queue.spread(ctx, requests)
}

// seasonSearches batches episodes into one search per season.
func seasonSearches(title domain.TitleID, episodes []catalogapi.Episode) []SearchRequest {
	requests := []SearchRequest{}
	seasons := []int{}
	for _, ep := range episodes {
		i := slices.Index(seasons, ep.Season)
		if i < 0 {
			seasons = append(seasons, ep.Season)
			requests = append(requests, SearchRequest{Title: title, Episodes: []domain.EpisodeID{}, Trigger: api.TriggerAuto})
			i = len(requests) - 1
		}
		requests[i].Episodes = append(requests[i].Episodes, ep.ID)
	}
	return requests
}
