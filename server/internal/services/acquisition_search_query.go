package services

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"magpie/internal/clients"
	"magpie/internal/domain"
)

// Newznab category ranges.
const (
	movieCategoryFirst = 2000
	movieCategoryLast  = 2999
	tvCategoryFirst    = 5000
	tvCategoryLast     = 5999
)

// searchTarget is what one search looks for.
type searchTarget struct {
	Title domain.Title
	// Episodes are the searched episodes; empty searches the whole title.
	Episodes []domain.Episode
}

// seasonTargets splits a series search spanning several seasons, or the whole series, into one target per
// season: indexers answer a query without a season with a page of mixed episodes from anywhere.
func seasonTargets(target searchTarget, all []domain.Episode) []searchTarget {
	episodes := target.Episodes
	if len(episodes) == 0 {
		episodes = all
	}
	if target.Title.Kind != domain.MediaKindSeries || len(episodes) == 0 {
		return []searchTarget{target}
	}
	targets := []searchTarget{}
	seasons := []int{}
	for _, ep := range episodes {
		i := slices.Index(seasons, ep.Season)
		if i < 0 {
			seasons = append(seasons, ep.Season)
			targets = append(targets, searchTarget{Title: target.Title})
			i = len(targets) - 1
		}
		targets[i].Episodes = append(targets[i].Episodes, ep)
	}
	return targets
}

// queryPlans is queryPlan for each target.
func queryPlans(caps domain.TorznabCaps, targets []searchTarget) (plans [][]clients.TorznabQuery, hasIDTier bool) {
	for _, target := range targets {
		plan, withID := queryPlan(caps, target)
		plans = append(plans, plan)
		hasIDTier = hasIDTier || withID
	}
	return plans, hasIDTier
}

// queryPlan lists an indexer's query tiers in order: an ID query with whatever IDs its caps support,
// then a title query. hasIDTier is false when the caps support none of the title's IDs.
func queryPlan(caps domain.TorznabCaps, target searchTarget) (plan []clients.TorznabQuery, hasIDTier bool) {
	kind := target.Title.Kind
	params := caps.Params(kind)
	supports := func(p domain.TorznabParam) bool { return slices.Contains(params, p) }
	season, episode := episodeScope(target.Episodes)

	base := clients.TorznabQuery{Kind: kind, Categories: kindCategories(caps.Categories, kind)}
	numbered := supports(domain.ParamSeason) && (episode == nil || supports(domain.ParamEpisode))
	if numbered {
		base.Season, base.Episode = season, episode
	}

	byID := base
	external := target.Title.External
	if supports(domain.ParamTMDB) && external.Tmdb != 0 {
		byID.Tmdb, hasIDTier = external.Tmdb, true
	}
	if supports(domain.ParamIMDb) && external.Imdb != nil && *external.Imdb != "" {
		byID.Imdb, hasIDTier = *external.Imdb, true
	}
	if kind == domain.MediaKindSeries && supports(domain.ParamTVDB) && external.Tvdb != nil && *external.Tvdb != "" {
		byID.Tvdb, hasIDTier = *external.Tvdb, true
	}
	if hasIDTier {
		plan = append(plan, byID)
	}

	byTitle := base
	terms := []string{searchName(target.Title.Name)}
	switch {
	case kind == domain.MediaKindMovie && target.Title.Year != 0 && supports(domain.ParamYear):
		year := target.Title.Year
		byTitle.Year = &year
	case kind == domain.MediaKindMovie && target.Title.Year != 0:
		terms = append(terms, strconv.Itoa(target.Title.Year))
	case kind == domain.MediaKindSeries && season != nil && !numbered:
		terms = append(terms, episodeTerm(*season, episode))
	}
	byTitle.Query = strings.Join(terms, " ")
	return append(plan, byTitle), hasIDTier
}

// episodeScope narrows a series query: the season when every searched episode is in one, plus the
// episode when exactly one was searched.
func episodeScope(episodes []domain.Episode) (season, episode *int) {
	if len(episodes) == 0 {
		return nil, nil
	}
	first := episodes[0]
	if slices.ContainsFunc(episodes, func(ep domain.Episode) bool { return ep.Season != first.Season }) {
		return nil, nil
	}
	s := first.Season
	if len(episodes) == 1 {
		n := first.Number
		return &s, &n
	}
	return &s, nil
}

func episodeTerm(season int, episode *int) string {
	if episode == nil {
		return fmt.Sprintf("S%02d", season)
	}
	return fmt.Sprintf("S%02dE%02d", season, *episode)
}

func kindCategories(categories []int, kind domain.MediaKind) []int {
	first, last := movieCategoryFirst, movieCategoryLast
	if kind == domain.MediaKindSeries {
		first, last = tvCategoryFirst, tvCategoryLast
	}
	matching := []int{}
	for _, c := range categories {
		if c >= first && c <= last {
			matching = append(matching, c)
		}
	}
	if len(matching) == 0 {
		return nil
	}
	return matching
}

// searchName keeps letters, digits and spaces, which indexers search best on.
func searchName(name string) string {
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	}), " ")
}
