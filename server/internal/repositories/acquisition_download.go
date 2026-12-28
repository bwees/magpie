package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// ErrDownloadNotFound is an unknown download ID.
var ErrDownloadNotFound = apperr.New(apperr.KindNotFound, "download_not_found", "No such download")

func (r *AcquisitionRepository) InsertDownload(ctx context.Context, d domain.TrackedDownload) error {
	row, err := toDownloadRow(d)
	if err != nil {
		return err
	}
	return database.Tables(ctx, r.db).Downloads.Insert(ctx, &row)
}

func toDownloadRow(d domain.TrackedDownload) (models.DownloadRow, error) {
	episodes, err := json.Marshal(utils.NonNil(d.Episodes))
	if err != nil {
		return models.DownloadRow{}, err
	}
	quality, err := json.Marshal(d.Quality)
	if err != nil {
		return models.DownloadRow{}, err
	}
	return models.DownloadRow{
		ID: d.ID, TitleID: d.Title, EpisodeIDs: string(episodes), SearchID: d.Search, ReleaseID: d.Release,
		ReleaseName: d.ReleaseName, IndexerID: d.IndexerID, Indexer: d.Indexer, InfoHash: d.InfoHash,
		QbitHash: d.QbitHash, Quality: string(quality), CFScore: d.CFScore, SizeBytes: d.SizeBytes, State: d.State,
		Progress: d.Progress, SeedingMode: d.SeedingMode, Trigger: d.Trigger, Override: d.Override,
		Failure: d.Failure, GrabbedAt: d.GrabbedAt, CompletedAt: d.CompletedAt, RemovedAt: d.RemovedAt,
	}, nil
}

func (r *AcquisitionRepository) downloads(ctx context.Context, which ...ant.Cond) ([]domain.TrackedDownload, error) {
	rows, err := database.Tables(ctx, r.db).Downloads.Where(which...).OrderByDesc(&models.Downloads.GrabbedAt).ThenByDesc(&models.Downloads.ID).All(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]domain.TrackedDownload, 0, len(rows))
	for _, row := range rows {
		d, err := row.Download()
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, nil
}

// Download returns one download. ErrDownloadNotFound for an unknown ID.
func (r *AcquisitionRepository) Download(ctx context.Context, id domain.DownloadID) (domain.TrackedDownload, error) {
	row, err := one(database.Tables(ctx, r.db).Downloads.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return domain.TrackedDownload{}, ErrDownloadNotFound
	}
	if err != nil {
		return domain.TrackedDownload{}, err
	}
	return row.Download()
}

// ActiveDownloadsRow lists downloads still in qBittorrent, newest first.
func (r *AcquisitionRepository) ActiveDownloadsRow(ctx context.Context) ([]domain.TrackedDownload, error) {
	return r.downloads(ctx, ant.IsNull(&models.Downloads.RemovedAt))
}

// TitleDownloads lists every download of a title, removed ones included, newest first.
func (r *AcquisitionRepository) TitleDownloads(ctx context.Context, title domain.TitleID) ([]domain.TrackedDownload, error) {
	return r.downloads(ctx, ant.Eq(&models.Downloads.TitleID, title))
}

// IncomingDownloads lists the downloads of a title that are not in the library yet, newest first.
func (r *AcquisitionRepository) IncomingDownloads(ctx context.Context, title domain.TitleID) ([]domain.TrackedDownload, error) {
	return r.downloads(ctx, ant.Eq(&models.Downloads.TitleID, title), ant.IsNull(&models.Downloads.RemovedAt), ant.Ne(&models.Downloads.State, domain.DownloadStateImported))
}

func (r *AcquisitionRepository) HasActiveDownloads(ctx context.Context) (bool, error) {
	return database.Tables(ctx, r.db).Downloads.Where(ant.IsNull(&models.Downloads.RemovedAt), ant.NotIn(&models.Downloads.State, domain.FinishedStates...)).Exists(ctx)
}

// DownloadMarks reads the stored progress marks of some downloads.
func (r *AcquisitionRepository) DownloadMarks(ctx context.Context, ids []domain.DownloadID) (map[domain.DownloadID]domain.ProgressMark, error) {
	rows, err := database.Tables(ctx, r.db).DownloadMarks.Where(ant.In(&models.DownloadMarks.DownloadID, ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	marks := make(map[domain.DownloadID]domain.ProgressMark, len(rows))
	for _, row := range rows {
		marks[row.DownloadID] = domain.ProgressMark{Progress: row.Progress, At: row.At}
	}
	return marks, nil
}

// SaveDownloadMarks stores marks and drops those of downloads no longer fetching.
func (r *AcquisitionRepository) SaveDownloadMarks(ctx context.Context, marks map[domain.DownloadID]domain.ProgressMark) error {
	rows := make([]*models.DownloadMarkRow, 0, len(marks))
	for id, mark := range marks {
		rows = append(rows, &models.DownloadMarkRow{DownloadID: id, Progress: mark.Progress, At: mark.At.UTC()})
	}
	return r.db.Write(ctx, func(ctx context.Context) error {
		tables := database.Tables(ctx, r.db)
		if _, err := tables.DownloadMarks.InsertMany(ctx, rows, ant.WithConflict(ant.OnConflict(&models.DownloadMarks.DownloadID))); err != nil {
			return err
		}
		fetching := tables.Downloads.Where(ant.IsNull(&models.Downloads.RemovedAt), ant.In(&models.Downloads.State, domain.FetchingStates...))
		return only(tables.DownloadMarks.Where(ant.NotInSub(&models.DownloadMarks.DownloadID, ant.SubOf(fetching, &models.Downloads.ID))).Delete(ctx))
	})
}

// MoveDownload changes a download's state only while it is still in one of from, so a repeated
// check can't apply the same change twice. It reports whether the row changed.
func (r *AcquisitionRepository) MoveDownload(ctx context.Context, id domain.DownloadID, from []domain.DownloadState, to domain.DownloadState) (bool, error) {
	return r.changeDownload(ctx, id, from, ant.Set(&models.Downloads.State, to))
}

// CompleteDownload moves a download from DOWNLOADING to COMPLETED, as MoveDownload does.
func (r *AcquisitionRepository) CompleteDownload(ctx context.Context, id domain.DownloadID, progress float64, at time.Time) (bool, error) {
	return r.changeDownload(ctx, id, []domain.DownloadState{domain.DownloadStateDownloading},
		ant.Set(&models.Downloads.State, domain.DownloadStateCompleted),
		ant.Set(&models.Downloads.Progress, progress),
		ant.Set(&models.Downloads.CompletedAt, &at),
	)
}

// DropDownload records why a download left qBittorrent before its import, as MoveDownload does.
func (r *AcquisitionRepository) DropDownload(ctx context.Context, id domain.DownloadID, from []domain.DownloadState, to domain.DownloadState, failure string, at time.Time) (bool, error) {
	return r.changeDownload(ctx, id, from,
		ant.Set(&models.Downloads.State, to),
		ant.Set(&models.Downloads.Failure, failure),
		ant.Set(&models.Downloads.RemovedAt, &at),
	)
}

// RetireDownload records that an IMPORTED download left qBittorrent. It stays IMPORTED.
func (r *AcquisitionRepository) RetireDownload(ctx context.Context, id domain.DownloadID, at time.Time) (bool, error) {
	return r.changeDownload(ctx, id, []domain.DownloadState{domain.DownloadStateImported}, ant.Set(&models.Downloads.RemovedAt, &at))
}

// MarkDownloadRemoved records that the user removed a download, whatever its state is.
func (r *AcquisitionRepository) MarkDownloadRemoved(ctx context.Context, id domain.DownloadID, at time.Time) (bool, error) {
	return r.changeDownload(ctx, id, domain.DownloadState("").Values(), ant.Set(&models.Downloads.State, domain.DownloadStateRemoved), ant.Set(&models.Downloads.RemovedAt, &at))
}

func (r *AcquisitionRepository) changeDownload(ctx context.Context, id domain.DownloadID, from []domain.DownloadState, changes ...ant.Assignment) (bool, error) {
	changed, err := database.Tables(ctx, r.db).Downloads.
		Where(ant.Eq(&models.Downloads.ID, id), ant.IsNull(&models.Downloads.RemovedAt), ant.In(&models.Downloads.State, from...)).
		Update(ctx, changes...)
	return changed > 0, err
}

// ActiveDownloads lists downloads not yet removed from qBittorrent, newest first.
func (r *AcquisitionRepository) ActiveDownloads(ctx context.Context) ([]domain.Download, error) {
	list, err := r.ActiveDownloadsRow(ctx)
	return publicDownloads(list), err
}

// DownloadsForTitle lists every download of a title, including removed ones, newest first.
func (r *AcquisitionRepository) DownloadsForTitle(ctx context.Context, title domain.TitleID) ([]domain.Download, error) {
	list, err := r.TitleDownloads(ctx, title)
	return publicDownloads(list), err
}

func publicDownloads(list []domain.TrackedDownload) []domain.Download {
	out := make([]domain.Download, 0, len(list))
	for _, d := range list {
		out = append(out, d.Download)
	}
	return out
}
