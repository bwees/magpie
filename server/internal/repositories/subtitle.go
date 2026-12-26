package repositories

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// openSubtitlesSessionID is the ID of the only row of its table.
const openSubtitlesSessionID = 1

// FileState is everything Subtitles stores about one media file.
type FileState struct {
	File      models.FileRow
	Subtitles []models.SubtitleRow
	Wanted    []models.WantedRow
	Blocked   map[int64]bool
}

// SubtitleRepository stores subtitles.
type SubtitleRepository struct {
	db *database.DB
}

func NewSubtitleRepository(d *database.DB) *SubtitleRepository {
	return &SubtitleRepository{db: d}
}

func (r *SubtitleRepository) State(ctx context.Context, file domain.MediaFileID) (FileState, bool, error) {
	tables := database.Tables(ctx, r.db)
	row, err := one(tables.SubtitleFiles.Find(ctx, file))
	if errors.Is(err, apperr.ErrNotFound) {
		return FileState{}, false, nil
	}
	if err != nil {
		return FileState{}, false, err
	}
	subs, err := r.ofFile(ctx, file)
	if err != nil {
		return FileState{}, false, err
	}
	wanted, err := r.Wanted(ctx, file)
	if err != nil {
		return FileState{}, false, err
	}
	blocks, err := tables.SubtitleBlocks.Where(ant.Eq(&models.SubtitleBlocks.MediaFileID, file)).All(ctx)
	if err != nil {
		return FileState{}, false, err
	}
	blocked := map[int64]bool{}
	for _, b := range blocks {
		blocked[b.ProviderFileID] = true
	}
	return FileState{File: row, Subtitles: subs, Wanted: wanted, Blocked: blocked}, true, nil
}

func (r *SubtitleRepository) ofFile(ctx context.Context, file domain.MediaFileID) ([]models.SubtitleRow, error) {
	return all(database.Tables(ctx, r.db).Subtitles.Where(ant.Eq(&models.Subtitles.MediaFileID, file)).
		OrderBy(&models.Subtitles.Language).ThenBy(&models.Subtitles.Forced).ThenBy(&models.Subtitles.SDH).
		ThenBy(&models.Subtitles.AddedAt).ThenBy(&models.Subtitles.ID).All(ctx))
}

// Wanted lists the wanted tracks of a file, in the order of the languages.
func (r *SubtitleRepository) Wanted(ctx context.Context, file domain.MediaFileID) ([]models.WantedRow, error) {
	return all(database.Tables(ctx, r.db).WantedTracks.Where(ant.Eq(&models.WantedTracks.MediaFileID, file)).
		OrderBy(&models.WantedTracks.Position).ThenBy(&models.WantedTracks.Forced).All(ctx))
}

func (r *SubtitleRepository) Subtitle(ctx context.Context, id domain.SubtitleID) (models.SubtitleRow, error) {
	row, err := one(database.Tables(ctx, r.db).Subtitles.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, domain.ErrSubtitleNotFound
	}
	return row, err
}

// Session is what OpenSubtitles last said about the login and the quota. It is empty before the first login.
func (r *SubtitleRepository) Session(ctx context.Context) (models.SubtitleSessionRow, error) {
	row, err := one(database.Tables(ctx, r.db).SubtitleSessions.Find(ctx, openSubtitlesSessionID))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, nil
	}
	return row, err
}

func (r *SubtitleRepository) SaveSession(ctx context.Context, s models.SubtitleSessionRow) error {
	s.ID = openSubtitlesSessionID
	return only(database.Tables(ctx, r.db).SubtitleSessions.Upsert(ctx, &s, ant.OnConflict(&models.SubtitleSessions.ID)))
}

func (r *SubtitleRepository) InsertFile(ctx context.Context, f models.FileRow) error {
	return database.Tables(ctx, r.db).SubtitleFiles.Insert(ctx, &f)
}

func (r *SubtitleRepository) SetSettled(ctx context.Context, file domain.MediaFileID, settled bool) error {
	return r.updateFile(ctx, file, ant.Set(&models.SubtitleFiles.Settled, settled))
}

func (r *SubtitleRepository) SetFileEpisodes(ctx context.Context, file domain.MediaFileID, episodes []domain.EpisodeID) error {
	return r.updateFile(ctx, file, ant.Set(&models.SubtitleFiles.EpisodeIDs, ant.JSON[[]domain.EpisodeID]{V: episodes}))
}

func (r *SubtitleRepository) updateFile(ctx context.Context, file domain.MediaFileID, change ant.Assignment) error {
	return only(database.Tables(ctx, r.db).SubtitleFiles.Where(ant.Eq(&models.SubtitleFiles.MediaFileID, file)).Update(ctx, change))
}

func (r *SubtitleRepository) InsertSubtitles(ctx context.Context, subs ...models.SubtitleRow) error {
	return only(database.Tables(ctx, r.db).Subtitles.InsertMany(ctx, ant.Pointers(subs)))
}

func (r *SubtitleRepository) DeleteSubtitles(ctx context.Context, ids ...domain.SubtitleID) error {
	return only(database.Tables(ctx, r.db).Subtitles.Where(ant.In(&models.Subtitles.ID, ids...)).Delete(ctx))
}

func (r *SubtitleRepository) SaveWanted(ctx context.Context, rows ...models.WantedRow) error {
	track := ant.OnConflict(&models.WantedTracks.MediaFileID).And(ant.F(&models.WantedTracks.Language)).And(ant.F(&models.WantedTracks.Forced))
	return only(database.Tables(ctx, r.db).WantedTracks.InsertMany(ctx, ant.Pointers(rows), ant.WithConflict(track)))
}

func (r *SubtitleRepository) DeleteWanted(ctx context.Context, rows []models.WantedRow) error {
	for _, row := range rows {
		_, err := database.Tables(ctx, r.db).WantedTracks.Where(ant.Eq(&models.WantedTracks.MediaFileID, row.MediaFileID),
			ant.Eq(&models.WantedTracks.Language, row.Language), ant.Eq(&models.WantedTracks.Forced, row.Forced)).Delete(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}

// Block stops searches from picking the provider's file for this media file.
func (r *SubtitleRepository) Block(ctx context.Context, file domain.MediaFileID, providerFileID int64) error {
	row := models.BlockRow{MediaFileID: file, ProviderFileID: providerFileID}
	return only(database.Tables(ctx, r.db).SubtitleBlocks.
		Upsert(ctx, &row, ant.OnConflict(&models.SubtitleBlocks.MediaFileID).And(ant.F(&models.SubtitleBlocks.ProviderFileID)).DoNothing()))
}

// DeleteFile drops everything stored for a file and returns its sidecar paths.
func (r *SubtitleRepository) DeleteFile(ctx context.Context, file domain.MediaFileID) ([]string, error) {
	subs, err := r.ofFile(ctx, file)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, s := range subs {
		if s.Path != "" {
			paths = append(paths, s.Path)
		}
	}
	tables := database.Tables(ctx, r.db)
	for _, remove := range []func(context.Context) (int64, error){
		tables.Subtitles.Where(ant.Eq(&models.Subtitles.MediaFileID, file)).Delete,
		tables.WantedTracks.Where(ant.Eq(&models.WantedTracks.MediaFileID, file)).Delete,
		tables.SubtitleBlocks.Where(ant.Eq(&models.SubtitleBlocks.MediaFileID, file)).Delete,
		tables.SubtitleFiles.Where(ant.Eq(&models.SubtitleFiles.MediaFileID, file)).Delete,
	} {
		if _, err := remove(ctx); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// MoveSidecars repoints a file's subtitles from each old path to its new one. Paths the file doesn't use
// are skipped.
func (r *SubtitleRepository) MoveSidecars(ctx context.Context, file domain.MediaFileID, moves []events.SidecarMove) error {
	for _, m := range moves {
		_, err := database.Tables(ctx, r.db).Subtitles.Where(ant.Eq(&models.Subtitles.MediaFileID, file), ant.Eq(&models.Subtitles.Path, m.OldPath)).
			Update(ctx, ant.Set(&models.Subtitles.Path, m.NewPath))
		if err != nil {
			return err
		}
	}
	return nil
}

// PathInUse reports whether any stored subtitle still points at path.
func (r *SubtitleRepository) PathInUse(ctx context.Context, path string) (bool, error) {
	return database.Tables(ctx, r.db).Subtitles.Where(ant.Eq(&models.Subtitles.Path, path)).Exists(ctx)
}

// FilesAfter lists files in ID order after a cursor, optionally of one title.
func (r *SubtitleRepository) FilesAfter(ctx context.Context, title *domain.TitleID, after domain.MediaFileID, limit int) ([]models.FileRow, error) {
	q := database.Tables(ctx, r.db).SubtitleFiles.Where(ant.Gt(&models.SubtitleFiles.MediaFileID, after))
	if title != nil {
		q = q.Where(ant.Eq(&models.SubtitleFiles.TitleID, *title))
	}
	return all(q.OrderBy(&models.SubtitleFiles.MediaFileID).Limit(limit).All(ctx))
}

// DueFiles lists files with a wanted track to search again: missing or pending, due, not waiting on quota.
func (r *SubtitleRepository) DueFiles(ctx context.Context, now time.Time) ([]domain.MediaFileID, error) {
	due := database.Tables(ctx, r.db).WantedTracks.Where(
		ant.In(&models.WantedTracks.Status, domain.WantedStatusPending, domain.WantedStatusMissing),
		ant.IsNull(&models.WantedTracks.Candidate),
		ant.Or(ant.IsNull(&models.WantedTracks.NextAttemptAt), ant.Lte(&models.WantedTracks.NextAttemptAt, &now)),
	)
	return ant.Pluck(ctx, due.Distinct().OrderBy(&models.WantedTracks.MediaFileID), &models.WantedTracks.MediaFileID)
}

// WaitingDownloads lists accepted candidates whose quota wait is over, in quota order.
func (r *SubtitleRepository) WaitingDownloads(ctx context.Context, now time.Time) ([]models.WantedRow, error) {
	rows, err := all(database.Tables(ctx, r.db).WantedTracks.
		Where(ant.IsNotNull(&models.WantedTracks.Candidate), ant.Lte(&models.WantedTracks.NextAttemptAt, &now)).
		OrderBy(&models.WantedTracks.CreatedAt).All(ctx))
	slices.SortStableFunc(rows, func(a, b models.WantedRow) int { return cmp.Compare(a.Priority.Rank(), b.Priority.Rank()) })
	return rows, err
}

// Upgradable lists provider subtitles still inside their upgrade window.
func (r *SubtitleRepository) Upgradable(ctx context.Context, now time.Time) ([]models.SubtitleRow, error) {
	return all(database.Tables(ctx, r.db).Subtitles.
		Where(ant.Eq(&models.Subtitles.Source, domain.SourceProvider), ant.Gt(&models.Subtitles.UpgradeUntil, &now)).
		OrderBy(&models.Subtitles.AddedAt).ThenBy(&models.Subtitles.ID).All(ctx))
}
