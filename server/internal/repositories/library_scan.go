package repositories

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

const (
	// ScanFolderFound: reported to Catalog, waiting for a match.
	ScanFolderFound domain.ScanFolderStatus = "FOUND"
	// ScanFolderLinked: its videos are media files of the matched title.
	ScanFolderLinked domain.ScanFolderStatus = "LINKED"
	// ScanFolderIgnored: matched, but it holds no playable video.
	ScanFolderIgnored domain.ScanFolderStatus = "IGNORED"
)

var ErrScanFolderMissing = errors.New("library: no scan folder at that path")

func (r *LibraryRepository) ScanFolder(ctx context.Context, path string) (models.ScanFolderRow, error) {
	row, err := one(database.Tables(ctx, r.db).ScanFolders.Find(ctx, path))
	return row, named(err, ErrScanFolderMissing)
}

func (r *LibraryRepository) ScanFolders(ctx context.Context) ([]models.ScanFolderRow, error) {
	return all(database.Tables(ctx, r.db).ScanFolders.OrderBy(&models.ScanFolders.Path).All(ctx))
}

// SaveScanFolder inserts the row, or updates its status and title while keeping when it was first found.
func (r *LibraryRepository) SaveScanFolder(ctx context.Context, row models.ScanFolderRow) error {
	return only(database.Tables(ctx, r.db).ScanFolders.Upsert(ctx, &row, ant.OnConflict(&models.ScanFolders.Path).DoUpdate(
		ant.F(&models.ScanFolders.RootFolderID), ant.F(&models.ScanFolders.Kind), ant.F(&models.ScanFolders.Status),
		ant.F(&models.ScanFolders.TitleID), ant.F(&models.ScanFolders.UpdatedAt),
	)))
}

func (r *LibraryRepository) SetScanFolderStatus(ctx context.Context, path string, status domain.ScanFolderStatus, at time.Time) error {
	return only(database.Tables(ctx, r.db).ScanFolders.Where(ant.Eq(&models.ScanFolders.Path, path)).
		Update(ctx, ant.Set(&models.ScanFolders.Status, status), ant.Set(&models.ScanFolders.UpdatedAt, at)))
}

// ScanCounts are the scan folders by status.
type ScanCounts struct {
	Found, Linked, Ignored int
}

type scanCount struct {
	Status domain.ScanFolderStatus
	Count  int64
}

var scanCounts = ant.Fields[scanCount]()

func (r *LibraryRepository) ScanCounts(ctx context.Context) (ScanCounts, error) {
	rows, err := ant.Project[scanCount](database.Tables(ctx, r.db).ScanFolders.GroupBy(&models.ScanFolders.Status),
		ant.Into(&scanCounts.Status, &models.ScanFolders.Status),
		ant.IntoExpr(&scanCounts.Count, ant.Count()),
	).All(ctx)
	var counts ScanCounts
	for _, row := range rows {
		counts.Found += int(row.Count)
		switch row.Status {
		case ScanFolderLinked:
			counts.Linked = int(row.Count)
		case ScanFolderIgnored:
			counts.Ignored = int(row.Count)
		}
	}
	return counts, err
}

// RenameProblems are the reasons a title's files kept their old names after a renumbering, by file.
func (r *LibraryRepository) RenameProblems(ctx context.Context, title domain.TitleID) (map[domain.MediaFileID]string, error) {
	rows, err := database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.TitleID, title), ant.Ne(&models.MediaFiles.RenameProblem, "")).All(ctx)
	problems := make(map[domain.MediaFileID]string, len(rows))
	for _, row := range rows {
		problems[row.ID] = row.RenameProblem
	}
	return problems, err
}

func (r *LibraryRepository) FlagRenameProblem(ctx context.Context, id domain.MediaFileID, problem string) error {
	return only(database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.ID, id)).Update(ctx, ant.Set(&models.MediaFiles.RenameProblem, problem)))
}

// MoveMediaFile records a renamed file's new path and episode numbers and clears any earlier rename problem.
func (r *LibraryRepository) MoveMediaFile(ctx context.Context, id domain.MediaFileID, path, etag string, episodes []domain.EpisodeRef) error {
	_, err := database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.ID, id)).Update(ctx,
		ant.Set(&models.MediaFiles.Path, path), ant.Set(&models.MediaFiles.ETag, etag), ant.Set(&models.MediaFiles.RenameProblem, ""))
	if err != nil {
		return err
	}
	if _, err := database.Tables(ctx, r.db).MediaFileEpisodes.Where(ant.Eq(&models.MediaFileEpisodes.MediaFileID, id)).Delete(ctx); err != nil {
		return err
	}
	return r.insertFileEpisodes(ctx, id, episodes)
}
