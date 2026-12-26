package catalog

import (
	"context"
	"errors"
	"log/slog"

	"magpie/internal/catalog/api"
	"magpie/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type importSourceKind string

const (
	importSourceTitle   importSourceKind = "TITLE"
	importSourceEpisode importSourceKind = "EPISODE"
)

type importSourceRow struct {
	SourceKey domain.SourceKey `gorm:"primaryKey"`
	Kind      importSourceKind
	TargetID  string
}

func (importSourceRow) TableName() string { return "catalog_import_sources" }

var _ api.Importer = (*Service)(nil)

type importKey struct {
	kind domain.MediaKind
	tmdb domain.TmdbID
}

// importMetadata is what TMDB says about a title the migration creates, fetched before the transaction.
type importMetadata struct {
	movie  TmdbMovie
	series seriesSnapshot
}

func (m importMetadata) images(kind domain.MediaKind) TmdbImages {
	if kind == domain.MediaKindSeries {
		return m.series.series.Images
	}
	return m.movie.Images
}

// ImportTitles implements api.Importer. Titles a source or (kind, tmdbId) already names are reused as they
// are; new ones are fetched from TMDB and stored in one transaction with Origin MIGRATION, each publishing
// TitleAdded{Origin: MIGRATION}. Episodes map by their Magpie numbering; one TMDB lacks is left out.
func (s *Service) ImportTitles(ctx context.Context, in []api.ImportTitle) (api.ImportedTitles, error) {
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return api.ImportedTitles{}, err
	}
	fetched := map[importKey]importMetadata{}
	for _, title := range in {
		key := importKey{kind: title.Kind, tmdb: title.Tmdb}
		if _, done := fetched[key]; done {
			continue
		}
		known, err := s.importedTitle(ctx, title)
		if err != nil {
			return api.ImportedTitles{}, err
		}
		if known != nil {
			continue
		}
		if fetched[key], err = s.fetchImport(ctx, title, meta.Language); err != nil {
			return api.ImportedTitles{}, err
		}
	}

	var out api.ImportedTitles
	var created []api.ImportTitle
	err = s.db.Write(ctx, func(ctx context.Context) error {
		out = api.ImportedTitles{Titles: map[domain.SourceKey]domain.TitleID{}, Episodes: map[domain.SourceKey]domain.EpisodeID{}}
		created = nil
		var added []api.TitleAdded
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
		return api.ImportedTitles{}, err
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
func (s *Service) importedTitle(ctx context.Context, in api.ImportTitle) (*titleRow, error) {
	var sources []importSourceRow
	if err := s.db.Conn(ctx).Where("source_key = ? AND kind = ?", in.Source, importSourceTitle).Limit(1).Find(&sources).Error; err != nil {
		return nil, err
	}
	if len(sources) > 0 {
		row, err := s.repo.title(ctx, domain.TitleID(sources[0].TargetID))
		if err == nil {
			return &row, nil
		}
		if !errors.Is(err, api.ErrNotFound) {
			return nil, err
		}
	}
	row, err := s.repo.titleByTmdb(ctx, in.Kind, in.Tmdb)
	if errors.Is(err, api.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Service) fetchImport(ctx context.Context, in api.ImportTitle, lang string) (importMetadata, error) {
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
func (s *Service) importTitle(ctx context.Context, in api.ImportTitle, meta importMetadata, region string) (domain.TitleID, *api.TitleAdded, error) {
	known, err := s.importedTitle(ctx, in)
	if err != nil {
		return "", nil, err
	}
	if known != nil {
		id := domain.TitleID(known.ID)
		return id, nil, saveImportSource(s.db.Conn(ctx), in.Source, importSourceTitle, string(id))
	}
	var row titleRow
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
	if err := saveImportSource(s.db.Conn(ctx), in.Source, importSourceTitle, row.ID); err != nil {
		return "", nil, err
	}
	return id, &api.TitleAdded{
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
func applyImport(row *titleRow, in api.ImportTitle) error {
	if len(in.Aliases) > 0 {
		aliases, err := encodeAliases(in.Aliases)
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
		row.TvdbID, row.ImdbID, row.ExternalIDSource = in.External.Tvdb, in.External.Imdb, ExternalIDSourceImport
	}
	return nil
}

func (s *Service) createImportedMovie(ctx context.Context, in api.ImportTitle, movie TmdbMovie, region string) (titleRow, error) {
	row, err := s.movieRow(movie, region)
	if err != nil {
		return titleRow{}, err
	}
	if err := applyImport(&row, in); err != nil {
		return titleRow{}, err
	}
	return row, s.repo.createTitle(ctx, row)
}

// createImportedSeries stores a series with the source app's episode monitoring. A season is monitored when
// any of its imported episodes is.
func (s *Service) createImportedSeries(ctx context.Context, in api.ImportTitle, snap seriesSnapshot) (titleRow, []domain.EpisodeID, error) {
	row := s.newSeriesRow(in.Tmdb)
	row.EpisodeGroupID = snap.groupID
	row.MonitorFutureSeasons = in.MonitorNewSeasons
	row, _, err := s.createSeries(ctx, row, snap, noSeason)
	if err != nil {
		return titleRow{}, nil, err
	}
	if err := applyImport(&row, in); err != nil {
		return titleRow{}, nil, err
	}
	if err := s.repo.saveTitle(ctx, row); err != nil {
		return titleRow{}, nil, err
	}
	id := domain.TitleID(row.ID)
	episodes, err := s.repo.titleEpisodes(ctx, id)
	if err != nil {
		return titleRow{}, nil, err
	}
	wanted := map[episodeNumber]bool{}
	for _, e := range in.Episodes {
		wanted[episodeNumber{Season: e.Season, Number: e.Number}] = e.Monitored
	}
	monitoredSeasons := map[int]bool{}
	monitored := []domain.EpisodeID{}
	for i := range episodes {
		e := &episodes[i]
		e.Monitored = wanted[e.number()]
		if e.Monitored {
			monitoredSeasons[e.SeasonNumber] = true
			monitored = append(monitored, domain.EpisodeID(e.ID))
		}
	}
	if err := s.repo.saveEpisodes(ctx, episodes); err != nil {
		return titleRow{}, nil, err
	}
	seasons, err := s.repo.seasonRows(ctx, id)
	if err != nil {
		return titleRow{}, nil, err
	}
	for _, season := range seasons {
		season.Monitored = monitoredSeasons[season.Number]
		if err := s.repo.saveSeason(ctx, season); err != nil {
			return titleRow{}, nil, err
		}
	}
	return row, monitored, nil
}

// importEpisodes maps each episode source to the title's episode at that numbering, keeping a source's
// earlier mapping.
func (s *Service) importEpisodes(ctx context.Context, title domain.TitleID, in []api.ImportEpisode, out map[domain.SourceKey]domain.EpisodeID) error {
	if len(in) == 0 {
		return nil
	}
	episodes, err := s.repo.titleEpisodes(ctx, title)
	if err != nil {
		return err
	}
	byNumber := map[episodeNumber]domain.EpisodeID{}
	owned := map[domain.EpisodeID]bool{}
	for _, e := range episodes {
		byNumber[e.number()] = domain.EpisodeID(e.ID)
		owned[domain.EpisodeID(e.ID)] = true
	}
	sources := make([]domain.SourceKey, 0, len(in))
	for _, e := range in {
		sources = append(sources, e.Source)
	}
	var known []importSourceRow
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
		id, ok := byNumber[episodeNumber{Season: e.Season, Number: e.Number}]
		if !ok {
			continue
		}
		if err := saveImportSource(s.db.Conn(ctx), e.Source, importSourceEpisode, string(id)); err != nil {
			return err
		}
		out[e.Source] = id
	}
	return nil
}

func saveImportSource(tx *gorm.DB, source domain.SourceKey, kind importSourceKind, target string) error {
	row := importSourceRow{SourceKey: source, Kind: kind, TargetID: target}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
