package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"unicode"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

const (
	// MatchThreshold is the score a lone candidate needs to match a folder without the admin.
	MatchThreshold = 0.9
	// reviewCandidates is how many TMDB results a review row offers.
	reviewCandidates = 5
	// A year off by one is common (a festival premiere, a late release); further off is likely another film.
	nearYearFactor    = 0.95
	unknownYearFactor = 0.95
	wrongYearFactor   = 0.6

	candidatePosterSize = "w154"
	andWord             = " and "
)

// MatchFolder matches a folder Library found: its TMDB tag first, else a lone search result scoring at least
// MatchThreshold. A match creates the Title if it's new and publishes ScanFolderMatched; anything else waits in
// the review queue. A folder Catalog has seen before is left alone.
func (s *CatalogService) MatchFolder(ctx context.Context, found events.FolderFound) error {
	if _, err := s.catalog.ScanReviewByPath(ctx, found.Path); !errors.Is(err, domain.ErrScanReviewNotFound) {
		return err
	}
	matched := func(ctx context.Context, title domain.TitleID) error {
		return s.catalog.InsertScanReview(ctx, s.newScanReview(found, domain.ScanReviewMatched, &title, nil))
	}
	if found.TmdbHint != nil {
		err := s.matchFolder(ctx, found.Path, found.Kind, *found.TmdbHint, matched)
		if !errors.Is(err, clients.ErrTmdbNotFound) {
			return err
		}
		slog.WarnContext(ctx, "catalog: TMDB doesn't know the folder's tag; searching instead", "folder", found.Path, "tmdb", *found.TmdbHint)
	}
	candidates, err := s.candidates(ctx, found)
	if err != nil {
		return err
	}
	if lone, ok := certain(candidates); ok {
		return s.matchFolder(ctx, found.Path, found.Kind, lone.Tmdb, matched)
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		return s.catalog.InsertScanReview(ctx, s.newScanReview(found, domain.ScanReviewPending, nil, candidates))
	})
}

func (s *CatalogService) newScanReview(found events.FolderFound, state domain.ScanReviewState, title *domain.TitleID, candidates []domain.ScanCandidate) models.ScanReviewRow {
	if candidates == nil {
		candidates = []domain.ScanCandidate{}
	}
	encoded, _ := json.Marshal(candidates)
	now := s.clock.Now().UTC()
	return models.ScanReviewRow{
		ID: domain.NewID[string](), FolderPath: found.Path, Kind: found.Kind, ParsedTitle: found.ParsedTitle,
		ParsedYear: found.Year, TmdbHint: found.TmdbHint, Candidates: string(encoded), State: state, TitleID: title,
		CreatedAt: now, UpdatedAt: now,
	}
}

// candidates searches TMDB for the folder's title and keeps the best results of its kind, best first.
func (s *CatalogService) candidates(ctx context.Context, found events.FolderFound) ([]domain.ScanCandidate, error) {
	if strings.TrimSpace(found.ParsedTitle) == "" {
		return nil, nil
	}
	page, err := s.tmdb.Search(ctx, found.ParsedTitle, 1)
	if err != nil {
		return nil, err
	}
	var candidates []domain.ScanCandidate
	for _, item := range page.Items {
		if item.Kind != found.Kind {
			continue
		}
		candidates = append(candidates, domain.ScanCandidate{
			Tmdb: item.ID, Kind: item.Kind, Name: item.Name, Year: item.Year, Overview: item.Overview,
			PosterPath: item.PosterPath, Score: matchScore(found, item),
		})
	}
	slices.SortStableFunc(candidates, func(a, b domain.ScanCandidate) int { return cmp.Compare(b.Score, a.Score) })
	return candidates[:min(len(candidates), reviewCandidates)], nil
}

// certain returns the only candidate scoring at least MatchThreshold.
func certain(candidates []domain.ScanCandidate) (domain.ScanCandidate, bool) {
	sure := slices.DeleteFunc(slices.Clone(candidates), func(c domain.ScanCandidate) bool { return c.Score < MatchThreshold })
	if len(sure) != 1 {
		return domain.ScanCandidate{}, false
	}
	return sure[0], true
}

// matchScore is how alike the folder's title is to the result's name, lowered when the years disagree.
func matchScore(found events.FolderFound, item clients.TmdbSearchItem) float64 {
	score := max(similarity(found.ParsedTitle, item.Name), similarity(found.ParsedTitle, item.OriginalName))
	if found.Year == nil {
		return score
	}
	switch diff := *found.Year - item.Year; {
	case item.Year == 0:
		return score * unknownYearFactor
	case diff == 0:
		return score
	case diff == 1 || diff == -1:
		return score * nearYearFactor
	}
	return score * wrongYearFactor
}

// similarity is 1 minus the edit distance between the normalised names, over the longer one's length.
func similarity(a, b string) float64 {
	x, y := []rune(normaliseName(a)), []rune(normaliseName(b))
	longest := max(len(x), len(y))
	if longest == 0 {
		return 0
	}
	return 1 - float64(editDistance(x, y))/float64(longest)
}

// normaliseName lowercases a name, spells out "&" and turns punctuation into single spaces.
func normaliseName(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), "&", andWord)
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// editDistance is the Levenshtein distance between two rune slices.
func editDistance(a, b []rune) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := range a {
		current[0] = i + 1
		for j := range b {
			substitution := previous[j]
			if a[i] != b[j] {
				substitution++
			}
			current[j+1] = min(previous[j+1]+1, current[j]+1, substitution)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

// matchFolder links a folder to a TMDB title: it fetches the title unless it's tracked, then in one
// transaction creates it if it's new, lets record note the match, and publishes ScanFolderMatched.
func (s *CatalogService) matchFolder(ctx context.Context, folder string, kind domain.MediaKind, tmdb domain.TmdbID, record func(ctx context.Context, title domain.TitleID) error) error {
	create, images, err := s.scannedTitle(ctx, folder, kind, tmdb)
	if err != nil {
		return err
	}
	var added *events.TitleAdded
	err = s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.catalog.TitleByTmdbRow(ctx, kind, tmdb)
		title := domain.TitleID(row.ID)
		switch {
		case errors.Is(err, apperr.ErrNotFound) && create != nil:
			event, err := create(ctx)
			if err != nil {
				return err
			}
			added, title = &event, event.Title
		case errors.Is(err, apperr.ErrNotFound):
			return domain.ErrMatchedTitleGone
		case err != nil:
			return err
		}
		if err := record(ctx, title); err != nil {
			return err
		}
		if added != nil {
			if err := s.publish(ctx, *added); err != nil {
				return err
			}
		}
		return s.publish(ctx, events.ScanFolderMatched{Folder: folder, Title: title})
	})
	if err != nil || added == nil {
		return err
	}
	if err := s.cacheImages(ctx, added.Title, images); err != nil {
		slog.WarnContext(ctx, "caching title images failed; the refresh job retries", "title", added.Title, "error", err)
	}
	return nil
}

// scannedTitle fetches an untracked title from TMDB and returns how to store it; create is nil for a tracked one.
func (s *CatalogService) scannedTitle(ctx context.Context, folder string, kind domain.MediaKind, tmdb domain.TmdbID) (create func(ctx context.Context) (events.TitleAdded, error), images clients.TmdbImages, err error) {
	_, err = s.catalog.TitleByTmdbRow(ctx, kind, tmdb)
	if !errors.Is(err, apperr.ErrNotFound) {
		return nil, clients.TmdbImages{}, err
	}
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return nil, clients.TmdbImages{}, err
	}
	if kind == domain.MediaKindSeries {
		snap, err := s.fetchSeries(ctx, tmdb, "", meta.Language)
		if err != nil {
			return nil, clients.TmdbImages{}, err
		}
		return func(ctx context.Context) (events.TitleAdded, error) { return s.createScannedSeries(ctx, snap, folder) }, snap.series.Images, nil
	}
	movie, err := s.tmdb.Movie(ctx, tmdb, meta.Language)
	if err != nil {
		return nil, clients.TmdbImages{}, err
	}
	return func(ctx context.Context) (events.TitleAdded, error) {
		return s.createScannedMovie(ctx, movie, meta.ReleaseRegion, folder)
	}, movie.Images, nil
}

// createScannedMovie stores a monitored movie on the default profile and returns its TitleAdded{LIBRARY_SCAN}.
func (s *CatalogService) createScannedMovie(ctx context.Context, movie clients.TmdbMovie, region, folder string) (events.TitleAdded, error) {
	row, err := s.movieRow(movie, region)
	if err != nil {
		return events.TitleAdded{}, err
	}
	row.Monitored = true
	row.Origin = string(domain.OriginLibraryScan)
	if err := s.catalog.CreateTitle(ctx, row); err != nil {
		return events.TitleAdded{}, err
	}
	return events.TitleAdded{
		Title:      domain.TitleID(row.ID),
		Kind:       domain.MediaKindMovie,
		External:   domain.ExternalIDs{Tmdb: movie.ID, Tvdb: row.TvdbID, Imdb: row.ImdbID},
		Monitored:  []domain.EpisodeID{},
		Released:   row.Released,
		Origin:     domain.OriginLibraryScan,
		ScanFolder: folder,
	}, nil
}

// createScannedSeries stores a series on the default profile with every regular season and future seasons
// monitored, as a whole-series request would, and returns its TitleAdded{LIBRARY_SCAN}.
func (s *CatalogService) createScannedSeries(ctx context.Context, snap seriesSnapshot, folder string) (events.TitleAdded, error) {
	row := s.newSeriesRow(snap.series.ID)
	row.Monitored = true
	row.MonitorFutureSeasons = true
	row.Origin = string(domain.OriginLibraryScan)
	row, changes, err := s.createSeries(ctx, row, snap, regularSeason)
	if err != nil {
		return events.TitleAdded{}, err
	}
	return events.TitleAdded{
		Title:      domain.TitleID(row.ID),
		Kind:       domain.MediaKindSeries,
		External:   domain.ExternalIDs{Tmdb: snap.series.ID, Tvdb: row.TvdbID, Imdb: row.ImdbID},
		Monitored:  changes.monitored(),
		Released:   row.Released,
		Origin:     domain.OriginLibraryScan,
		ScanFolder: folder,
	}, nil
}

// ScanReviews lists the folders waiting for the admin, oldest first.
func (s *CatalogService) ScanReviews(ctx context.Context) ([]domain.ScanReview, error) {
	rows, err := s.catalog.ScanReviews(ctx, domain.ScanReviewPending)
	if err != nil {
		return nil, err
	}
	reviews := make([]domain.ScanReview, 0, len(rows))
	for _, row := range rows {
		review, err := s.scanReviewView(row)
		if err != nil {
			return nil, err
		}
		reviews = append(reviews, review)
	}
	return reviews, nil
}

func (s *CatalogService) scanReviewView(row models.ScanReviewRow) (domain.ScanReview, error) {
	review, err := row.Review()
	if err != nil {
		return domain.ScanReview{}, err
	}
	for i, c := range review.Candidates {
		if c.PosterPath != "" {
			review.Candidates[i].PosterURL = s.tmdb.ImageURL(c.PosterPath, candidatePosterSize)
		}
	}
	return review, nil
}

// MatchScanReview matches a pending folder to the TMDB title the admin picked.
func (s *CatalogService) MatchScanReview(ctx context.Context, id string, tmdb domain.TmdbID) (domain.ScanReview, error) {
	row, err := s.pendingReview(ctx, id)
	if err != nil {
		return domain.ScanReview{}, err
	}
	err = s.matchFolder(ctx, row.FolderPath, row.Kind, tmdb, func(ctx context.Context, title domain.TitleID) error {
		return s.resolveReview(ctx, id, domain.ScanReviewMatched, &title)
	})
	if err != nil {
		return domain.ScanReview{}, err
	}
	return s.reviewByID(ctx, id)
}

// IgnoreScanReview leaves a pending folder out of the library; later scans don't ask again.
func (s *CatalogService) IgnoreScanReview(ctx context.Context, id string) (domain.ScanReview, error) {
	if _, err := s.pendingReview(ctx, id); err != nil {
		return domain.ScanReview{}, err
	}
	err := s.db.Write(ctx, func(ctx context.Context) error { return s.resolveReview(ctx, id, domain.ScanReviewIgnored, nil) })
	if err != nil {
		return domain.ScanReview{}, err
	}
	return s.reviewByID(ctx, id)
}

func (s *CatalogService) pendingReview(ctx context.Context, id string) (models.ScanReviewRow, error) {
	row, err := s.catalog.ScanReview(ctx, id)
	if err != nil {
		return models.ScanReviewRow{}, err
	}
	if row.State != domain.ScanReviewPending {
		return models.ScanReviewRow{}, domain.ErrScanReviewResolved
	}
	return row, nil
}

func (s *CatalogService) resolveReview(ctx context.Context, id string, state domain.ScanReviewState, title *domain.TitleID) error {
	moved, err := s.catalog.ResolveScanReview(ctx, id, state, title, s.clock.Now().UTC())
	if err == nil && !moved {
		return domain.ErrScanReviewResolved
	}
	return err
}

func (s *CatalogService) reviewByID(ctx context.Context, id string) (domain.ScanReview, error) {
	row, err := s.catalog.ScanReview(ctx, id)
	if err != nil {
		return domain.ScanReview{}, err
	}
	return s.scanReviewView(row)
}
