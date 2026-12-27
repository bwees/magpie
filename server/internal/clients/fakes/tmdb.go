package fakes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
)

const (
	TMDBMovie         scripted.Method = "TMDB.Movie"
	TMDBSeries        scripted.Method = "TMDB.Series"
	TMDBSeason        scripted.Method = "TMDB.Season"
	TMDBEpisodeGroups scripted.Method = "TMDB.EpisodeGroups"
	TMDBEpisodeGroup  scripted.Method = "TMDB.EpisodeGroup"
	TMDBFind          scripted.Method = "TMDB.Find"
	TMDBSearch        scripted.Method = "TMDB.Search"
	TMDBTrending      scripted.Method = "TMDB.Trending"
	TMDBChanges       scripted.Method = "TMDB.Changes"
	TMDBImage         scripted.Method = "TMDB.Image"
	TMDBAnswer        scripted.Method = "TMDB.Answer"

	// SearchPageSize matches TMDB's page size.
	SearchPageSize = 20
	firstPage      = 1

	FakeImageHost = "https://images.tmdb.invalid/"
)

type seasonKey struct {
	series domain.TmdbID
	number int
}

type findKey struct {
	source, externalID string
}

type change struct {
	id domain.TmdbID
	at time.Time
}

// TMDB serves movies, series and images from memory. Languages and image sizes are ignored.
type TMDB struct {
	scripted.Script

	mu         sync.Mutex
	movies     map[domain.TmdbID]clients.TmdbMovie
	series     map[domain.TmdbID]clients.TmdbSeries
	seasons    map[seasonKey]clients.TmdbSeason
	groupsOf   map[domain.TmdbID][]clients.TmdbEpisodeGroupSummary
	groups     map[string]clients.TmdbEpisodeGroup
	found      map[findKey]clients.TmdbFindResult
	searchable []clients.TmdbSearchItem
	trending   []clients.TmdbSearchItem
	changes    map[domain.MediaKind][]change
	images     map[string][]byte
	answers    map[string]string
}

var _ clients.TMDB = (*TMDB)(nil)

func NewTMDB() *TMDB {
	return &TMDB{
		movies:   map[domain.TmdbID]clients.TmdbMovie{},
		series:   map[domain.TmdbID]clients.TmdbSeries{},
		seasons:  map[seasonKey]clients.TmdbSeason{},
		groupsOf: map[domain.TmdbID][]clients.TmdbEpisodeGroupSummary{},
		groups:   map[string]clients.TmdbEpisodeGroup{},
		found:    map[findKey]clients.TmdbFindResult{},
		changes:  map[domain.MediaKind][]change{},
		images:   map[string][]byte{},
		answers:  map[string]string{},
	}
}

// PutMovie adds a movie and makes it searchable.
func (f *TMDB) PutMovie(m clients.TmdbMovie) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.movies[m.ID] = m
	item := clients.TmdbSearchItem{ID: m.ID, Kind: domain.MediaKindMovie, Name: m.Title, OriginalName: m.OriginalTitle, Overview: m.Overview, PosterPath: m.Images.Poster}
	if m.ReleaseDate != nil {
		item.Year = m.ReleaseDate.Year()
	}
	f.searchable = append(f.searchable, item)
}

// PutSeries adds a series and makes it searchable.
func (f *TMDB) PutSeries(s clients.TmdbSeries) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.series[s.ID] = s
	item := clients.TmdbSearchItem{ID: s.ID, Kind: domain.MediaKindSeries, Name: s.Name, OriginalName: s.OriginalName, Overview: s.Overview, PosterPath: s.Images.Poster}
	if s.FirstAirDate != nil {
		item.Year = s.FirstAirDate.Year()
	}
	f.searchable = append(f.searchable, item)
}

func (f *TMDB) PutSeason(s clients.TmdbSeason) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seasons[seasonKey{s.Series, s.Number}] = s
}

// PutEpisodeGroup adds a group and lists it under the series.
func (f *TMDB) PutEpisodeGroup(series domain.TmdbID, g clients.TmdbEpisodeGroup) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.groups[g.ID] = g
	summary := clients.TmdbEpisodeGroupSummary{ID: g.ID, Name: g.Name, Type: g.Type, GroupCount: len(g.Groups)}
	for _, season := range g.Groups {
		summary.EpisodeCount += len(season.Episodes)
	}
	f.groupsOf[series] = append(f.groupsOf[series], summary)
}

// PutFind sets what Find returns for an external ID.
func (f *TMDB) PutFind(source, externalID string, r clients.TmdbFindResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.found[findKey{source, externalID}] = r
}

func (f *TMDB) SetTrending(items ...clients.TmdbSearchItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trending = items
}

// PutAnswer sets the JSON that Answer returns for a path, with each query.
func (f *TMDB) PutAnswer(path, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[path] = body
}

// MarkChanged records that a movie or series changed at a time, for Changes.
func (f *TMDB) MarkChanged(kind domain.MediaKind, id domain.TmdbID, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changes[kind] = append(f.changes[kind], change{id: id, at: at})
}

func (f *TMDB) PutImage(path string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images[path] = data
}

func (f *TMDB) Movie(ctx context.Context, id domain.TmdbID, _ string) (clients.TmdbMovie, error) {
	if err := f.Enter(ctx, TMDBMovie); err != nil {
		return clients.TmdbMovie{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return lookup(f.movies, id)
}

func (f *TMDB) Series(ctx context.Context, id domain.TmdbID, _ string) (clients.TmdbSeries, error) {
	if err := f.Enter(ctx, TMDBSeries); err != nil {
		return clients.TmdbSeries{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return lookup(f.series, id)
}

func (f *TMDB) Season(ctx context.Context, id domain.TmdbID, season int, _ string) (clients.TmdbSeason, error) {
	if err := f.Enter(ctx, TMDBSeason); err != nil {
		return clients.TmdbSeason{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return lookup(f.seasons, seasonKey{id, season})
}

func (f *TMDB) EpisodeGroups(ctx context.Context, id domain.TmdbID) ([]clients.TmdbEpisodeGroupSummary, error) {
	if err := f.Enter(ctx, TMDBEpisodeGroups); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.series[id]; !ok {
		return nil, clients.ErrTmdbNotFound
	}
	return append([]clients.TmdbEpisodeGroupSummary{}, f.groupsOf[id]...), nil
}

func (f *TMDB) EpisodeGroup(ctx context.Context, groupID string) (clients.TmdbEpisodeGroup, error) {
	if err := f.Enter(ctx, TMDBEpisodeGroup); err != nil {
		return clients.TmdbEpisodeGroup{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return lookup(f.groups, groupID)
}

// Find returns an empty result for unknown IDs, as TMDB does.
func (f *TMDB) Find(ctx context.Context, source string, externalID string) (clients.TmdbFindResult, error) {
	if err := f.Enter(ctx, TMDBFind); err != nil {
		return clients.TmdbFindResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.found[findKey{source, externalID}], nil
}

// Search matches query case-insensitively against names, in the order items were added.
func (f *TMDB) Search(ctx context.Context, query string, page int) (clients.TmdbSearchPage, error) {
	if err := f.Enter(ctx, TMDBSearch); err != nil {
		return clients.TmdbSearchPage{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	needle := strings.ToLower(query)
	matched := []clients.TmdbSearchItem{}
	for _, item := range f.searchable {
		if strings.Contains(strings.ToLower(item.Name), needle) || strings.Contains(strings.ToLower(item.OriginalName), needle) {
			matched = append(matched, item)
		}
	}
	page = max(page, firstPage)
	start := min((page-firstPage)*SearchPageSize, len(matched))
	end := min(start+SearchPageSize, len(matched))
	return clients.TmdbSearchPage{
		Page:         page,
		TotalPages:   (len(matched) + SearchPageSize - 1) / SearchPageSize,
		TotalResults: len(matched),
		Items:        matched[start:end],
	}, nil
}

func (f *TMDB) Trending(ctx context.Context, _ string) ([]clients.TmdbSearchItem, error) {
	if err := f.Enter(ctx, TMDBTrending); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]clients.TmdbSearchItem{}, f.trending...), nil
}

func (f *TMDB) Answer(ctx context.Context, path string, _ url.Values) (json.RawMessage, error) {
	if err := f.Enter(ctx, TMDBAnswer); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	answer, ok := f.answers[path]
	if !ok {
		return nil, clients.ErrTmdbNotFound
	}
	return json.RawMessage(answer), nil
}

func (f *TMDB) Changes(ctx context.Context, kind domain.MediaKind, since time.Time) ([]domain.TmdbID, error) {
	if err := f.Enter(ctx, TMDBChanges); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := []domain.TmdbID{}
	for _, c := range f.changes[kind] {
		if c.at.After(since) {
			ids = append(ids, c.id)
		}
	}
	return ids, nil
}

func (f *TMDB) Image(ctx context.Context, path string, _ string) (io.ReadCloser, error) {
	if err := f.Enter(ctx, TMDBImage); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := lookup(f.images, path)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// ImageURL points at FakeImageHost, which serves nothing; tests compare the URL only.
func (f *TMDB) ImageURL(path string, size string) string {
	return FakeImageHost + size + path
}

func lookup[K comparable, V any](m map[K]V, key K) (V, error) {
	v, ok := m[key]
	if !ok {
		return v, clients.ErrTmdbNotFound
	}
	return v, nil
}
