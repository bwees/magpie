package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/library/api"

	"gorm.io/gorm/clause"
)

type importSourceRow struct {
	SourceKey domain.SourceKey   `gorm:"primaryKey"`
	MediaFile domain.MediaFileID `gorm:"column:media_file_id"`
}

func (importSourceRow) TableName() string { return "library_import_sources" }

var _ api.Importer = (*Service)(nil)

// ImportRootFolders implements api.Importer. Each folder must exist and be writable; one that is already a
// root folder is kept. The hardlink check is logged, since a migrated library may live elsewhere.
func (s *Service) ImportRootFolders(ctx context.Context, in []api.ImportRootFolder) error {
	folders, err := s.repo.RootFolders(ctx)
	if err != nil {
		return err
	}
	for _, root := range in {
		path := filepath.Clean(root.Path)
		if slices.ContainsFunc(folders, func(f RootFolder) bool { return f.Path == path }) {
			continue
		}
		folder, err := s.AddRootFolder(ctx, root.Kind, path)
		if errors.Is(err, ErrRootFolderExists) {
			continue
		}
		if err != nil {
			return fmt.Errorf("root folder %s: %w", path, err)
		}
		folders = append(folders, folder.RootFolder)
		if folder.Link != LinkHardlink {
			slog.InfoContext(ctx, "library: an imported root folder can't take hardlinked imports", "path", path, "link", folder.Link)
		}
	}
	return nil
}

// migratedVideo is an imported file as found on disk, inspected before the write transaction.
type migratedVideo struct {
	in       api.ImportMediaFile
	root     RootFolder
	episodes []domain.EpisodeRef
	placed   placedVideo
}

// ImportMediaFiles implements api.Importer. Files are linked where they are, without moving or renaming
// them, and each new one publishes FileImported{Origin: MIGRATION}. A file that's gone from disk or lies
// outside every root folder is left out; a path Library already holds maps to that file.
func (s *Service) ImportMediaFiles(ctx context.Context, in []api.ImportMediaFile) (map[domain.SourceKey]domain.MediaFileID, error) {
	roots, err := s.repo.RootFolders(ctx)
	if err != nil {
		return nil, err
	}
	known, err := s.knownImports(ctx, in)
	if err != nil {
		return nil, err
	}
	sidecarsByDir := map[string][]sourceFile{}
	var videos []migratedVideo
	for _, file := range in {
		if _, ok := known[file.Source]; ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		video, ok, err := s.inspectMigrated(ctx, file, roots, sidecarsByDir)
		if err != nil {
			return nil, err
		}
		if ok {
			videos = append(videos, video)
		}
	}

	var out map[domain.SourceKey]domain.MediaFileID
	err = s.db.Write(ctx, func(ctx context.Context) error {
		var err error
		if out, err = s.knownImports(ctx, in); err != nil {
			return err
		}
		var events []domain.Message
		for _, v := range videos {
			if _, ok := out[v.in.Source]; ok {
				continue
			}
			imported, err := s.linkMigrated(ctx, v)
			if err != nil {
				return err
			}
			out[v.in.Source] = imported.MediaFile
			events = append(events, importedEvents(imported)...)
		}
		return s.publish(ctx, events...)
	})
	return out, err
}

// knownImports maps the sources already imported, and those whose path Library already holds, to their files.
func (s *Service) knownImports(ctx context.Context, in []api.ImportMediaFile) (map[domain.SourceKey]domain.MediaFileID, error) {
	sources := make([]domain.SourceKey, 0, len(in))
	paths := make([]string, 0, len(in))
	for _, file := range in {
		sources = append(sources, file.Source)
		paths = append(paths, filepath.Clean(file.Path))
	}
	var imported []importSourceRow
	if err := s.db.Conn(ctx).Where("source_key IN ?", sources).Find(&imported).Error; err != nil {
		return nil, err
	}
	var held []mediaFileRow
	if err := s.db.Conn(ctx).Select("id", "path").Where("path IN ?", paths).Find(&held).Error; err != nil {
		return nil, err
	}
	existing := map[domain.MediaFileID]bool{}
	byPath := map[string]domain.MediaFileID{}
	for _, row := range held {
		existing[row.ID] = true
		byPath[row.Path] = row.ID
	}
	var stillThere []domain.MediaFileID
	ids := make([]domain.MediaFileID, 0, len(imported))
	for _, row := range imported {
		ids = append(ids, row.MediaFile)
	}
	if err := s.db.Conn(ctx).Model(&mediaFileRow{}).Where("id IN ?", ids).Pluck("id", &stillThere).Error; err != nil {
		return nil, err
	}
	for _, id := range stillThere {
		existing[id] = true
	}
	known := map[domain.SourceKey]domain.MediaFileID{}
	for _, row := range imported {
		if existing[row.MediaFile] {
			known[row.SourceKey] = row.MediaFile
		}
	}
	for _, file := range in {
		if id, ok := byPath[filepath.Clean(file.Path)]; ok {
			if _, done := known[file.Source]; !done {
				known[file.Source] = id
			}
		}
	}
	return known, nil
}

// inspectMigrated stats, hashes and probes a file and finds its episodes' numbering and its sidecars.
func (s *Service) inspectMigrated(ctx context.Context, file api.ImportMediaFile, roots []RootFolder, sidecarsByDir map[string][]sourceFile) (migratedVideo, bool, error) {
	path := filepath.Clean(file.Path)
	i := slices.IndexFunc(roots, func(r RootFolder) bool { return isWithin(r.Path, path) })
	if i < 0 {
		slog.WarnContext(ctx, "library: a migrated file lies outside every root folder", "path", path)
		return migratedVideo{}, false, nil
	}
	episodes, err := s.episodeRefs(ctx, file.Episodes)
	if err != nil {
		return migratedVideo{}, false, err
	}
	if file.Rename {
		path = s.renameMigrated(ctx, file.Title, path, roots[i], episodes)
	}
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		slog.WarnContext(ctx, "library: a migrated file is gone from disk", "path", path)
		return migratedVideo{}, false, nil
	}
	if err != nil {
		return migratedVideo{}, false, err
	}
	osHash, err := s.hasher.OSHash(path)
	if err != nil {
		return migratedVideo{}, false, err
	}
	media, err := s.prober.Probe(ctx, path)
	if err != nil && !errors.Is(err, ErrProbeFailed) {
		return migratedVideo{}, false, err
	}
	dir := filepath.Dir(path)
	sources, listed := sidecarsByDir[dir]
	if !listed {
		if sources, err = s.walk(dir); err != nil {
			return migratedVideo{}, false, err
		}
		sidecarsByDir[dir] = sources
	}
	planned := plannedVideo{
		source: sourceFile{abs: path, size: info.Size, kind: FileVideo}, episodes: episodes, info: media, target: path,
		sidecars: scannedSidecars(path, sources),
	}
	return migratedVideo{
		in: file, root: roots[i], episodes: episodes,
		placed: placedVideo{plannedVideo: planned, size: info.Size, etag: etagOf(info), osHash: osHash},
	}, true, nil
}

// renameMigrated moves a file and its sidecars to the fixed naming and returns where it now is. A file that
// can't move, or whose title or episodes Catalog doesn't know, stays where it was.
func (s *Service) renameMigrated(ctx context.Context, titleID domain.TitleID, path string, root RootFolder, episodes []domain.EpisodeRef) string {
	title, err := s.catalog.Title(ctx, titleID)
	if err != nil {
		slog.WarnContext(ctx, "library: a migrated file keeps its name; its title isn't known", "path", path, "error", err)
		return path
	}
	ext := strings.ToLower(filepath.Ext(path))
	target := moviePath(root.Path, title, ext)
	if title.Kind == domain.MediaKindSeries {
		if len(episodes) == 0 {
			return path
		}
		target = episodePath(root.Path, title, episodes, ext)
	}
	if result := s.moveFiles([]fileMove{{from: path, to: target}})[0]; result.err != nil {
		slog.WarnContext(ctx, "library: a migrated file keeps its name", "path", path, "want", target, "error", result.err)
		return path
	}
	s.removeEmptyDirs(filepath.Dir(path), root.Path)
	return target
}

// episodeRefs adds each episode's current numbering, in order. An episode Catalog doesn't know is left out.
func (s *Service) episodeRefs(ctx context.Context, ids []domain.EpisodeID) ([]domain.EpisodeRef, error) {
	refs := make([]domain.EpisodeRef, 0, len(ids))
	for _, id := range ids {
		e, err := s.catalog.Episode(ctx, id)
		if errors.Is(err, catalogapi.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		refs = append(refs, domain.EpisodeRef{Episode: e.ID, Season: e.Season, Number: e.Number})
	}
	slices.SortFunc(refs, func(a, b domain.EpisodeRef) int {
		if a.Season != b.Season {
			return a.Season - b.Season
		}
		return a.Number - b.Number
	})
	return refs, nil
}

// linkMigrated stores one migrated file and returns its FileImported.
func (s *Service) linkMigrated(ctx context.Context, v migratedVideo) (api.FileImported, error) {
	importedAt := s.clock.Now().UTC()
	if !v.in.AddedAt.IsZero() {
		importedAt = v.in.AddedAt.UTC()
	}
	file := storedFile{
		MediaFile: api.MediaFile{
			ID: domain.NewID[domain.MediaFileID](), Title: v.in.Title, Episodes: v.episodes,
			RootFolder: v.root.Path, Path: v.placed.target, Size: v.placed.size, Quality: v.in.Quality,
			ReleaseName: strings.TrimSpace(v.in.ReleaseName), OSHash: v.placed.osHash, MediaInfo: v.placed.info,
			Origin: domain.OriginMigration, ImportedAt: importedAt, Available: true,
		},
		RootFolderID: v.root.ID,
		ETag:         v.placed.etag,
	}
	if err := insertMediaFile(s.db.Conn(ctx), file); err != nil {
		return api.FileImported{}, err
	}
	source := importSourceRow{SourceKey: v.in.Source, MediaFile: file.ID}
	err := s.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&source).Error
	return importedEvent(file, v.placed.sidecars), err
}
