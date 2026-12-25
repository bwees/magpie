package services

import (
	"context"
	"errors"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrImportNotStopped = apperr.New(apperr.KindConflict, "import_not_stopped", "only a failed or manual import can be retried or removed")
	ErrInvalidMapping   = apperr.New(apperr.KindInvalid, "invalid_file_mapping", "the file mapping is not valid")
)

// stoppedImports are the statuses of the imports queue in Activity.
var stoppedImports = []domain.ImportStatus{domain.ImportFailed, domain.ImportManual}

// ImportView is an import with what the imports queue shows about its title.
type ImportView struct {
	events.Import
	TitleName string
	Kind      domain.MediaKind
	// Episodes are the series' episodes, for the file → episode picker; empty for a movie.
	Episodes []domain.Episode
}

// Imports lists imports in the given statuses, most recently changed first.
func (s *LibraryService) Imports(ctx context.Context, statuses []domain.ImportStatus) ([]ImportView, error) {
	imports, err := s.library.Imports(ctx, statuses)
	if err != nil {
		return nil, err
	}
	views := make([]ImportView, 0, len(imports))
	for _, imp := range imports {
		v, err := s.view(ctx, imp)
		if err != nil {
			return nil, err
		}
		views = append(views, v)
	}
	return views, nil
}

func (s *LibraryService) view(ctx context.Context, imp events.Import) (ImportView, error) {
	v := ImportView{Import: imp, Episodes: []domain.Episode{}}
	title, err := s.catalog.Title(ctx, imp.Title)
	if errors.Is(err, apperr.ErrNotFound) {
		return v, nil
	}
	if err != nil {
		return ImportView{}, err
	}
	v.TitleName, v.Kind = title.Name, title.Kind
	if title.Kind == domain.MediaKindSeries {
		if v.Episodes, err = s.catalog.Episodes(ctx, title.ID); err != nil {
			return ImportView{}, err
		}
	}
	return v, nil
}

// RetryImport runs a failed or manual import again with automatic mapping.
func (s *LibraryService) RetryImport(ctx context.Context, id domain.DownloadID) (ImportView, error) {
	return s.restart(ctx, id, nil)
}

// ImportManually runs a failed or manual import with the user's file → episodes mapping. Videos left out
// of the mapping aren't imported.
func (s *LibraryService) ImportManually(ctx context.Context, id domain.DownloadID, mapping []domain.FileMapping) (ImportView, error) {
	imp, err := s.library.Import(ctx, id)
	if err != nil {
		return ImportView{}, err
	}
	if err := s.checkMapping(ctx, imp, mapping); err != nil {
		return ImportView{}, err
	}
	return s.restart(ctx, id, mapping)
}

func (s *LibraryService) checkMapping(ctx context.Context, imp events.Import, mapping []domain.FileMapping) error {
	if len(mapping) == 0 {
		return ErrInvalidMapping.With("map at least one video")
	}
	title, err := s.catalog.Title(ctx, imp.Title)
	if err != nil {
		return err
	}
	if title.Kind == domain.MediaKindMovie && len(mapping) > 1 {
		return ErrInvalidMapping.With("a movie takes one video")
	}
	var episodes []domain.Episode
	if title.Kind == domain.MediaKindSeries {
		if episodes, err = s.catalog.Episodes(ctx, title.ID); err != nil {
			return err
		}
	}
	for _, m := range mapping {
		if !slices.ContainsFunc(imp.Files, func(f domain.ImportFile) bool { return f.Path == m.Path && f.Kind == domain.FileVideo }) {
			return ErrInvalidMapping.With("the download has no video %s", m.Path)
		}
		if title.Kind == domain.MediaKindSeries && len(m.Episodes) == 0 {
			return ErrInvalidMapping.With("pick the episodes of %s", m.Path)
		}
		for _, ep := range m.Episodes {
			if !slices.ContainsFunc(episodes, func(e domain.Episode) bool { return e.ID == ep }) {
				return ErrInvalidMapping.With("episode %s isn't in this series", ep)
			}
		}
	}
	return nil
}

func (s *LibraryService) restart(ctx context.Context, id domain.DownloadID, mapping []domain.FileMapping) (ImportView, error) {
	encoded, err := repositories.EncodeMapping(mapping)
	if err != nil {
		return ImportView{}, err
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if _, err := repositories.ImportIn(s.db.Conn(ctx), id); err != nil {
			return err
		}
		moved, err := repositories.MoveImport(s.db.Conn(ctx), id, stoppedImports, map[string]any{
			"status": domain.ImportPending, "mapping": encoded, "last_error": "", "updated_at": s.clock.Now().UTC(),
		})
		if err != nil {
			return err
		}
		if !moved {
			return ErrImportNotStopped
		}
		return s.jobs.Enqueue(ctx, newImport(id))
	})
	if err != nil {
		return ImportView{}, err
	}
	imp, err := s.library.Import(ctx, id)
	if err != nil {
		return ImportView{}, err
	}
	return s.view(ctx, imp)
}

// RemoveImport takes a failed or manual import off the queue and tells Acquisition to blocklist its
// release, delete the download with its data and grab another.
func (s *LibraryService) RemoveImport(ctx context.Context, id domain.DownloadID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		imp, err := repositories.ImportIn(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		moved, err := repositories.MoveImport(s.db.Conn(ctx), id, stoppedImports, map[string]any{"status": domain.ImportRemoved, "updated_at": s.clock.Now().UTC()})
		if err != nil {
			return err
		}
		if !moved {
			return ErrImportNotStopped
		}
		return s.publish(ctx, events.ImportRemoved{Download: id, Title: imp.Title, ReleaseName: imp.ReleaseName})
	})
}
