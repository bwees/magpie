package tmdb

import (
	"context"
	"errors"

	"magpie/internal/arrimport"
	"magpie/internal/clients"
	"magpie/internal/domain"
)

// matchingLanguage is TMDB's default language; the migration reads names only to match titles.
const matchingLanguage = ""

// ArrImport lets the migration use Catalog's TMDB adapter, and its rate limit, through its own port.
type ArrImport struct {
	tmdb clients.TMDB
}

func NewArrImport(tmdb clients.TMDB) ArrImport { return ArrImport{tmdb: tmdb} }

func notFound(err error) error {
	if errors.Is(err, clients.ErrTmdbNotFound) {
		return errors.Join(arrimport.ErrTmdbNotFound, err)
	}
	return err
}

func candidate(item clients.TmdbSearchItem) arrimport.TmdbCandidate {
	return arrimport.TmdbCandidate{Tmdb: item.ID, Kind: item.Kind, Name: item.Name, Year: item.Year}
}

func (m ArrImport) Series(ctx context.Context, id domain.TmdbID) (arrimport.TmdbSeries, error) {
	s, err := m.tmdb.Series(ctx, id, matchingLanguage)
	if err != nil {
		return arrimport.TmdbSeries{}, notFound(err)
	}
	out := arrimport.TmdbSeries{TmdbCandidate: arrimport.TmdbCandidate{Tmdb: s.ID, Kind: domain.MediaKindSeries, Name: s.Name}, Tvdb: s.External.Tvdb}
	if s.FirstAirDate != nil {
		out.Year = s.FirstAirDate.Year()
	}
	for _, season := range s.Seasons {
		out.Seasons = append(out.Seasons, season.Number)
	}
	return out, nil
}

const airDateLayout = "2006-01-02"

func (m ArrImport) Season(ctx context.Context, id domain.TmdbID, number int) (arrimport.TmdbSeason, error) {
	s, err := m.tmdb.Season(ctx, id, number, matchingLanguage)
	if err != nil {
		return arrimport.TmdbSeason{}, notFound(err)
	}
	out := arrimport.TmdbSeason{Number: s.Number}
	for _, e := range s.Episodes {
		episode := arrimport.TmdbEpisode{ID: int64(e.ID), Season: e.Season, Number: e.Number, Name: e.Name}
		if e.AirDate != nil {
			episode.AirDate = e.AirDate.UTC().Format(airDateLayout)
		}
		out.Episodes = append(out.Episodes, episode)
	}
	return out, nil
}

func (m ArrImport) EpisodeGroups(ctx context.Context, id domain.TmdbID) ([]arrimport.TmdbGroupSummary, error) {
	groups, err := m.tmdb.EpisodeGroups(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	out := make([]arrimport.TmdbGroupSummary, 0, len(groups))
	for _, g := range groups {
		out = append(out, arrimport.TmdbGroupSummary{ID: g.ID, Name: g.Name, Type: int(g.Type)})
	}
	return out, nil
}

func (m ArrImport) EpisodeGroup(ctx context.Context, groupID string) (arrimport.TmdbGroup, error) {
	g, err := m.tmdb.EpisodeGroup(ctx, groupID)
	if err != nil {
		return arrimport.TmdbGroup{}, notFound(err)
	}
	out := arrimport.TmdbGroup{ID: g.ID, Name: g.Name, Type: int(g.Type)}
	for _, season := range g.Groups {
		s := arrimport.TmdbGroupSeason{Order: season.Order}
		for _, entry := range season.Episodes {
			s.Episodes = append(s.Episodes, arrimport.TmdbGroupEntry{Episode: int64(entry.Episode), Order: entry.Order})
		}
		out.Seasons = append(out.Seasons, s)
	}
	return out, nil
}

func (m ArrImport) Find(ctx context.Context, source, externalID string) (arrimport.TmdbFound, error) {
	found, err := m.tmdb.Find(ctx, source, externalID)
	if err != nil {
		return arrimport.TmdbFound{}, notFound(err)
	}
	out := arrimport.TmdbFound{}
	for _, item := range found.Movies {
		out.Movies = append(out.Movies, candidate(item))
	}
	for _, item := range found.Series {
		out.Series = append(out.Series, candidate(item))
	}
	for _, e := range found.Episodes {
		out.Episodes = append(out.Episodes, arrimport.TmdbFoundEpisode{ID: int64(e.ID), Series: e.Series, Season: e.Season, Number: e.Number})
	}
	return out, nil
}

func (m ArrImport) Search(ctx context.Context, query string) ([]arrimport.TmdbCandidate, error) {
	page, err := m.tmdb.Search(ctx, query, 1)
	if err != nil {
		return nil, notFound(err)
	}
	out := make([]arrimport.TmdbCandidate, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, candidate(item))
	}
	return out, nil
}

func (m ArrImport) Movie(ctx context.Context, id domain.TmdbID) (arrimport.TmdbCandidate, error) {
	movie, err := m.tmdb.Movie(ctx, id, matchingLanguage)
	if err != nil {
		return arrimport.TmdbCandidate{}, notFound(err)
	}
	out := arrimport.TmdbCandidate{Tmdb: movie.ID, Kind: domain.MediaKindMovie, Name: movie.Title}
	if movie.ReleaseDate != nil {
		out.Year = movie.ReleaseDate.Year()
	}
	return out, nil
}
