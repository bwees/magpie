package repositories

import (
	"context"
	"encoding/json"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

var ErrImportNotFound = apperr.New(apperr.KindNotFound, "import_not_found", "no such import")

// InsertImport stores a new pending import. It reports false when the download already has one.
func (r *LibraryRepository) InsertImport(ctx context.Context, completed events.DownloadCompleted, now time.Time) (bool, error) {
	payload, err := json.Marshal(completed)
	if err != nil {
		return false, err
	}
	row := models.ImportRow{
		DownloadID: completed.Download, TitleID: completed.Title, ReleaseName: completed.ReleaseName,
		Status: domain.ImportPending, Payload: string(payload), Files: emptyJSONArray, CreatedAt: now, UpdatedAt: now,
	}
	return database.Tables(ctx, r.db).Imports.Upsert(ctx, &row, ant.OnConflict(&models.Imports.DownloadID).DoNothing())
}

func (r *LibraryRepository) Import(ctx context.Context, id domain.DownloadID) (events.Import, error) {
	row, err := one(database.Tables(ctx, r.db).Imports.Find(ctx, id))
	if err != nil {
		return events.Import{}, named(err, ErrImportNotFound)
	}
	return row.Imp()
}

// Imports lists imports in the given statuses, most recently changed first.
func (r *LibraryRepository) Imports(ctx context.Context, statuses []domain.ImportStatus) ([]events.Import, error) {
	rows, err := database.Tables(ctx, r.db).Imports.Where(ant.In(&models.Imports.Status, statuses...)).
		OrderByDesc(&models.Imports.UpdatedAt).ThenByDesc(&models.Imports.DownloadID).All(ctx)
	if err != nil {
		return nil, err
	}
	imports := make([]events.Import, 0, len(rows))
	for _, row := range rows {
		imp, err := row.Imp()
		if err != nil {
			return nil, err
		}
		imports = append(imports, imp)
	}
	return imports, nil
}

// CompleteImport records what became of the files of a pending import. It reports false when the import is not pending.
func (r *LibraryRepository) CompleteImport(ctx context.Context, id domain.DownloadID, files []domain.ImportFile, at time.Time) (bool, error) {
	encoded, err := json.Marshal(files)
	if err != nil {
		return false, err
	}
	return r.moveImport(ctx, id, pendingImport, at,
		ant.Set(&models.Imports.Status, domain.LibraryImportImported),
		ant.Set(&models.Imports.LastError, ""),
		ant.Set(&models.Imports.Files, string(encoded)),
	)
}

// StopImport ends a pending import with a problem, and keeps its files when the problem has none. It reports false
// when the import is not pending.
func (r *LibraryRepository) StopImport(ctx context.Context, id domain.DownloadID, status domain.ImportStatus, reason string, files []domain.ImportFile, at time.Time) (bool, error) {
	changes := []ant.Assignment{
		ant.Set(&models.Imports.Status, status), ant.Set(&models.Imports.LastError, reason), ant.Inc(&models.Imports.Attempts, 1),
	}
	if files != nil {
		encoded, err := json.Marshal(files)
		if err != nil {
			return false, err
		}
		changes = append(changes, ant.Set(&models.Imports.Files, string(encoded)))
	}
	return r.moveImport(ctx, id, pendingImport, at, changes...)
}

// RecordImportAttempt records a failed attempt of a pending import that will try again.
func (r *LibraryRepository) RecordImportAttempt(ctx context.Context, id domain.DownloadID, reason string, at time.Time) error {
	return only(r.moveImport(ctx, id, pendingImport, at, ant.Set(&models.Imports.LastError, reason), ant.Inc(&models.Imports.Attempts, 1)))
}

// RestartImport makes a stopped import pending again. It reports false when the import is not stopped.
func (r *LibraryRepository) RestartImport(ctx context.Context, id domain.DownloadID, mapping []domain.FileMapping, at time.Time) (bool, error) {
	var stored *string
	if mapping != nil {
		encoded, err := json.Marshal(mapping)
		if err != nil {
			return false, err
		}
		text := string(encoded)
		stored = &text
	}
	return r.moveImport(ctx, id, stoppedImport, at,
		ant.Set(&models.Imports.Status, domain.ImportPending),
		ant.Set(&models.Imports.Mapping, stored),
		ant.Set(&models.Imports.LastError, ""),
	)
}

// RemoveImport takes a stopped import off the queue. It reports false when the import is not stopped.
func (r *LibraryRepository) RemoveImport(ctx context.Context, id domain.DownloadID, at time.Time) (bool, error) {
	return r.moveImport(ctx, id, stoppedImport, at, ant.Set(&models.Imports.Status, domain.ImportRemoved))
}

var (
	pendingImport = ant.Eq(&models.Imports.Status, domain.ImportPending)
	stoppedImport = ant.In(&models.Imports.Status, domain.ImportFailed, domain.ImportManual)
)

func (r *LibraryRepository) moveImport(ctx context.Context, id domain.DownloadID, from ant.Cond, at time.Time, changes ...ant.Assignment) (bool, error) {
	moved, err := database.Tables(ctx, r.db).Imports.Where(ant.Eq(&models.Imports.DownloadID, id), from).
		Update(ctx, append(changes, ant.Set(&models.Imports.UpdatedAt, at))...)
	return moved > 0, err
}

// MigratedFiles maps the sources that were imported before to their files, without the files that are gone.
func (r *LibraryRepository) MigratedFiles(ctx context.Context, sources []domain.SourceKey) (map[domain.SourceKey]domain.MediaFileID, error) {
	tables := database.Tables(ctx, r.db)
	rows, err := tables.LibraryImportSources.Where(
		ant.In(&models.LibraryImportSources.SourceKey, sources...),
		ant.InSub(&models.LibraryImportSources.MediaFile, ant.SubOf(tables.MediaFiles.Query(), &models.MediaFiles.ID)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	files := make(map[domain.SourceKey]domain.MediaFileID, len(rows))
	for _, row := range rows {
		files[row.SourceKey] = row.MediaFile
	}
	return files, nil
}

func (r *LibraryRepository) SaveMigratedFile(ctx context.Context, source domain.SourceKey, file domain.MediaFileID) error {
	row := models.LibraryImportSourceRow{SourceKey: source, MediaFile: file}
	return only(database.Tables(ctx, r.db).LibraryImportSources.Upsert(ctx, &row, ant.OnConflict(&models.LibraryImportSources.SourceKey)))
}
