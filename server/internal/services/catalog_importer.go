package services

import (
	"context"
	"errors"
	"log/slog"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm/clause"
)

const (
	importSourceTitle   domain.ImportSourceKind = "TITLE"
	importSourceEpisode domain.ImportSourceKind = "EPISODE"
)

type importKey struct {
	kind domain.MediaKind
	tmdb domain.TmdbID
}

// importMetadata is what TMDB says about a title the migration creates, fetched before the transaction.
type importMetadata struct {
	movie  clients.TmdbMovie
	series seriesSnapshot
}

func (m importMetadata) images(kind domain.MediaKind) clients.TmdbImages {
	if kind == domain.MediaKindSeries {
		return m.series.series.Images
	}
	return m.movie.Images
}

// ImportTitles: titles a source or (kind, tmdbId) already names are reused as they
// are; new ones are fetched from TMDB and stored in one transaction with Origin MIGRATION, each publishing
// TitleAdded{Origin: MIGRATION}. Episodes map by their Magpie numbering; one TMDB lacks is left out.
func (s *CatalogService) ImportTitles(ctx context.Context, in []domain.ImportTitle) (domain.ImportedTitles, error) {
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return domain.ImportedTitles{}, err
	}
	fetched := map[importKey]importMetadata{}
	for _, title := range in {
		key := importKey{kind: title.Kind, tmdb: title.Tmdb}
		if _, done := fetched[key]; done {
			continue
		}
		known, err := s.importedTitle(ctx, title)
		if err != nil {
			return domain.ImportedTitles{}, err
		}
		if known != nil {
			continue
		}
		if fetched[key], err = s.fetchImport(ctx, title, meta.Language); err != nil {
			return domain.ImportedTitles{}, err
		}
	}

	var out domain.ImportedTitles
	var created []domain.ImportTitle
	err = s.db.Write(ctx, func(ctx context.Context) error {
		out = domain.ImportedTitles{Titles: map[domain.SourceKey]domain.TitleID{}, Episodes: map[domain.SourceKey]domain.EpisodeID{}}
		created = nil
		var added []events.TitleAdded
		for _, title := range in {
			id, event, err := s.importTitle(ctx, title, fetched[importKey{kind: title.Kind, tmdb: title.Tmdb}], meta.ReleaseRegion)
			if err != nil {
				return err
			}
			if event != nil {
				created = append(created, title)
				added = append(added, *event)
			}
			out.Titles[title.Source] = id
			if err := s.importEpisodes(ctx, id, title.Episodes, out.Episodes); err != nil {
				return err
			}
		}
		for _, event := range added {
			if err := s.publish(ctx, event); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.ImportedTitles{}, err
	}
	for _, title := range created {
		id := out.Titles[title.Source]
		images := fetched[importKey{kind: title.Kind, tmdb: title.Tmdb}].images(title.Kind)
		if err := s.cacheImages(ctx, id, images); err != nil {
			slog.WarnContext(ctx, "caching title images failed; the refresh job retries", "title", id, "error", err)
		}
	}
	return out, nil
}

// importedTitle is the Title a source or its (kind, tmdbId) already names, or nil.
func (s *CatalogService) importedTitle(ctx context.Context, in domain.ImportTitle) (*models.TitleRow, error) {
	var sources []models.ImportSourceRow
	if err := s.db.Conn(ctx).Where("source_key = ? AND kind = ?", in.Source, importSourceTitle).Limit(1).Find(&sources).Error; err != nil {
		return nil, err
	}
	if len(sources) > 0 {
		row, err := s.catalog.TitleRow(ctx, domain.TitleID(sources[0].TargetID))
		if err == nil {
			return &row, nil
		}
		if !errors.Is(err, apperr.ErrNotFound) {
			return nil, err
		}
	}
	row, err := s.catalog.TitleByTmdbRow(ctx, in.Kind, in.Tmdb)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *CatalogService) fetchImport(ctx context.Context, in domain.ImportTitle, lang string) (importMetadata, error) {
	if in.Kind == domain.MediaKindSeries {
		group := ""
		if in.EpisodeGroup != nil {
			group = *in.EpisodeGroup
		}
		snap, err := s.fetchSeries(ctx, in.Tmdb, group, lang)
		return importMetadata{series: snap}, err
	}
	movie, err := s.tmdb.Movie(ctx, in.Tmdb, lang)
	return importMetadata{movie: movie}, err
}

// importTitle finds or creates the Title for one source and records the source. A new Title has a TitleAdded.
func (s *CatalogService) importTitle(ctx context.Context, in domain.ImportTitle, meta importMetadata, region string) (domain.TitleID, *events.TitleAdded, error) {
	known, err := s.importedTitle(ctx, in)
	if err != nil {
		return "", nil, err
	}
	if known != nil {
		id := domain.TitleID(known.ID)
		return id, nil, s.saveImportSource(ctx, in.Source, importSourceTitle, string(id))
	}
	var row models.TitleRow
	var monitored []domain.EpisodeID
	if in.Kind == domain.MediaKindSeries {
		row, monitored, err = s.createImportedSeries(ctx, in, meta.series)
	} else {
		row, err = s.createImportedMovie(ctx, in, meta.movie, region)
	}
	if err != nil {
		return "", nil, err
	}
	id := domain.TitleID(row.ID)
	if err := s.saveImportSource(ctx, in.Source, importSourceTitle, row.ID); err != nil {
		return "", nil, err
	}
	return id, &events.TitleAdded{
		Title:     id,
		Kind:      in.Kind,
		External:  domain.ExternalIDs{Tmdb: in.Tmdb, Tvdb: row.TvdbID, Imdb: row.ImdbID},
		Profile:   in.Profile,
		Monitored: monitored,
		Released:  row.Released,
		Origin:    domain.OriginMigration,
	}, nil
}

// applyImport sets what the source app said about a title. External IDs are kept only when TMDB has none.
func applyImport(row *models.TitleRow, in domain.ImportTitle) error {
	if len(in.Aliases) > 0 {
		aliases, err := repositories.EncodeAliases(in.Aliases)
		if err != nil {
			return err
		}
		row.ImportedAliases = aliases
	}
	row.ProfileID = string(in.Profile)
	row.Monitored = in.Monitored
	row.Origin = string(domain.OriginMigration)
	if !in.AddedAt.IsZero() {
		row.AddedAt = in.AddedAt.UTC()
	}
	tmdbHasNone := row.TvdbID == nil && row.ImdbID == nil
	if tmdbHasNone && (in.External.Tvdb != nil || in.External.Imdb != nil) {
		row.TvdbID, row.ImdbID, row.ExternalIDSource = in.External.Tvdb, in.External.Imdb, repositories.ExternalIDSourceImport
	}
	return nil
}

func (s *CatalogService) createImportedMovie(ctx context.Context, in domain.ImportTitle, movie clients.TmdbMovie, region string) (models.TitleRow, error) {
	row, err := s.movieRow(movie, region)
	if err != nil {
		return models.TitleRow{}, err
	}
	if err := applyImport(&row, in); err != nil {
		return models.TitleRow{}, err
	}
	return row, s.catalog.CreateTitle(ctx, row)
}

// createImportedSeries stores a series with the source app's episode monitoring. A season is monitored when
// any of its imported episodes is.
func (s *CatalogService) createImportedSeries(ctx context.Context, in domain.ImportTitle, snap seriesSnapshot) (models.TitleRow, []domain.EpisodeID, error) {
	row := s.newSeriesRow(in.Tmdb)
	row.EpisodeGroupID = snap.groupID
	row.MonitorFutureSeasons = in.MonitorNewSeasons
	row, _, err := s.createSeries(ctx, row, snap, noSeason)
	if err != nil {
		return models.TitleRow{}, nil, err
	}
	if err := applyImport(&row, in); err != nil {
		return models.TitleRow{}, nil, err
	}
	if err := s.catalog.SaveTitle(ctx, row); err != nil {
		return models.TitleRow{}, nil, err
	}
	id := domain.TitleID(row.ID)
	episodes, err := s.catalog.TitleEpisodes(ctx, id)
	if err != nil {
		return models.TitleRow{}, nil, err
	}
	wanted := map[domain.EpisodeNumber]bool{}
	for _, e := range in.Episodes {
		wanted[domain.EpisodeNumber{Season: e.Season, Number: e.Number}] = e.Monitored
	}
	monitoredSeasons := map[int]bool{}
	monitored := []domain.EpisodeID{}
	for i := range episodes {
		e := &episodes[i]
		e.Monitored = wanted[e.Number()]
		if e.Monitored {
			monitoredSeasons[e.SeasonNumber] = true
			monitored = append(monitored, domain.EpisodeID(e.ID))
		}
	}
	if err := s.catalog.SaveEpisodes(ctx, episodes); err != nil {
		return models.TitleRow{}, nil, err
	}
	seasons, err := s.catalog.SeasonRows(ctx, id)
	if err != nil {
		return models.TitleRow{}, nil, err
	}
	for _, season := range seasons {
		season.Monitored = monitoredSeasons[season.Number]
		if err := s.catalog.SaveSeason(ctx, season); err != nil {
			return models.TitleRow{}, nil, err
		}
	}
	return row, monitored, nil
}

// importEpisodes maps each episode source to the title's episode at that numbering, keeping a source's
// earlier mapping.
func (s *CatalogService) importEpisodes(ctx context.Context, title domain.TitleID, in []domain.ImportEpisode, out map[domain.SourceKey]domain.EpisodeID) error {
	if len(in) == 0 {
		return nil
	}
	episodes, err := s.catalog.TitleEpisodes(ctx, title)
	if err != nil {
		return err
	}
	byNumber := map[domain.EpisodeNumber]domain.EpisodeID{}
	owned := map[domain.EpisodeID]bool{}
	for _, e := range episodes {
		byNumber[e.Number()] = domain.EpisodeID(e.ID)
		owned[domain.EpisodeID(e.ID)] = true
	}
	sources := make([]domain.SourceKey, 0, len(in))
	for _, e := range in {
		sources = append(sources, e.Source)
	}
	var known []models.ImportSourceRow
	if err := s.db.Conn(ctx).Where("source_key IN ? AND kind = ?", sources, importSourceEpisode).Find(&known).Error; err != nil {
		return err
	}
	earlier := map[domain.SourceKey]domain.EpisodeID{}
	for _, row := range known {
		earlier[row.SourceKey] = domain.EpisodeID(row.TargetID)
	}
	for _, e := range in {
		if id, ok := earlier[e.Source]; ok && owned[id] {
			out[e.Source] = id
			continue
		}
		id, ok := byNumber[domain.EpisodeNumber{Season: e.Season, Number: e.Number}]
		if !ok {
			continue
		}
		if err := s.saveImportSource(ctx, e.Source, importSourceEpisode, string(id)); err != nil {
			return err
		}
		out[e.Source] = id
	}
	return nil
}

func (s *CatalogService) saveImportSource(ctx context.Context, source domain.SourceKey, kind domain.ImportSourceKind, target string) error {
	row := models.ImportSourceRow{SourceKey: source, Kind: kind, TargetID: target}
	return s.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
