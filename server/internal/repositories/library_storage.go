package repositories

import (
	"context"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

// KeepKey is a kept movie or season; season is wholeTitle for a movie or a whole series.
type KeepKey struct {
	Title  domain.TitleID
	Season int
}

func (r *LibraryRepository) WatchHistory(ctx context.Context) (map[domain.MediaFileID][]models.WatchRow, error) {
	rows, err := all(database.Tables(ctx, r.db).WatchHistory.All(ctx))
	if err != nil {
		return nil, err
	}
	byFile := map[domain.MediaFileID][]models.WatchRow{}
	for _, row := range rows {
		byFile[row.MediaFileID] = append(byFile[row.MediaFileID], row)
	}
	return byFile, nil
}

func (r *LibraryRepository) Keeps(ctx context.Context) (map[KeepKey]bool, error) {
	rows, err := database.Tables(ctx, r.db).StorageKeeps.All(ctx)
	if err != nil {
		return nil, err
	}
	kept := make(map[KeepKey]bool, len(rows))
	for _, row := range rows {
		kept[KeepKey{Title: row.TitleID, Season: row.Season}] = true
	}
	return kept, nil
}

// FilePaths maps every media file's path to its ID.
func (r *LibraryRepository) FilePaths(ctx context.Context) (map[string]domain.MediaFileID, error) {
	return filePaths(ctx, database.Tables(ctx, r.db).MediaFiles.Query())
}

// FilesAt is FilePaths for the files at the paths.
func (r *LibraryRepository) FilesAt(ctx context.Context, paths []string) (map[string]domain.MediaFileID, error) {
	return filePaths(ctx, database.Tables(ctx, r.db).MediaFiles.Where(ant.In(&models.MediaFiles.Path, paths...)))
}

func filePaths(ctx context.Context, files *ant.Query[models.MediaFileRow]) (map[string]domain.MediaFileID, error) {
	rows, err := files.Column(&models.MediaFiles.ID).Column(&models.MediaFiles.Path).All(ctx)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]domain.MediaFileID, len(rows))
	for _, row := range rows {
		paths[row.Path] = row.ID
	}
	return paths, nil
}

func (r *LibraryRepository) ReplaceWatchHistory(ctx context.Context, rows []models.WatchRow) error {
	history := &database.Tables(ctx, r.db).WatchHistory
	if _, err := history.AllRows().Delete(ctx); err != nil {
		return err
	}
	return only(history.InsertMany(ctx, ant.Pointers(rows)))
}

func (r *LibraryRepository) IsKept(ctx context.Context, key KeepKey) (bool, error) {
	return database.Tables(ctx, r.db).StorageKeeps.Where(key.row()).Exists(ctx)
}

// ClearKeeps shows every season of a title in the suggestions again.
func (r *LibraryRepository) ClearKeeps(ctx context.Context, title domain.TitleID) error {
	return only(database.Tables(ctx, r.db).StorageKeeps.Where(ant.Eq(&models.StorageKeeps.TitleID, title)).Delete(ctx))
}

func (r *LibraryRepository) SetKeep(ctx context.Context, key KeepKey, kept bool, at time.Time) error {
	keeps := &database.Tables(ctx, r.db).StorageKeeps
	if !kept {
		return only(keeps.Where(key.row()).Delete(ctx))
	}
	return only(keeps.Upsert(ctx, &models.KeepRow{TitleID: key.Title, Season: key.Season, KeptAt: at},
		ant.OnConflict(&models.StorageKeeps.TitleID).And(ant.F(&models.StorageKeeps.Season)).DoNothing()))
}

func (k KeepKey) row() ant.Cond {
	return ant.And(ant.Eq(&models.StorageKeeps.TitleID, k.Title), ant.Eq(&models.StorageKeeps.Season, k.Season))
}
