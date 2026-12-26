package repositories

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// StagingDirName is the folder under each root that holds transcoded files until Library swaps them.
const StagingDirName = ".magpie-staging"

// LibraryRepository stores media files, imports and root folders.
type LibraryRepository struct {
	db *database.DB
}

func NewLibraryRepository(d *database.DB) *LibraryRepository {
	return &LibraryRepository{db: d}
}

func (r *LibraryRepository) InsertMediaFile(ctx context.Context, f domain.StoredFile) error {
	quality, err := json.Marshal(f.Quality)
	if err != nil {
		return err
	}
	info, err := json.Marshal(f.MediaInfo)
	if err != nil {
		return err
	}
	row := models.MediaFileRow{
		ID: f.ID, TitleID: f.Title, RootFolderID: f.RootFolderID, Path: f.Path, Size: f.Size,
		Quality: string(quality), ReleaseName: f.ReleaseName, OSHash: f.OSHash, MediaInfo: string(info),
		ETag: f.ETag, Origin: f.Origin, ImportedAt: f.ImportedAt, DownloadID: f.Download, InfoHash: f.InfoHash,
		Transcoded: f.Transcoded,
	}
	if f.Available {
		row.AvailableAt = &row.ImportedAt
	}
	if err := database.Tables(ctx, r.db).MediaFiles.Insert(ctx, &row); err != nil {
		return err
	}
	return r.insertFileEpisodes(ctx, f.ID, f.Episodes)
}

func (r *LibraryRepository) insertFileEpisodes(ctx context.Context, file domain.MediaFileID, refs []domain.EpisodeRef) error {
	rows := make([]*models.MediaFileEpisodeRow, 0, len(refs))
	for _, ref := range refs {
		rows = append(rows, &models.MediaFileEpisodeRow{MediaFileID: file, EpisodeID: ref.Episode, Season: ref.Season, Number: ref.Number})
	}
	return only(database.Tables(ctx, r.db).MediaFileEpisodes.InsertMany(ctx, rows))
}

// DeleteMediaFile reports false when the record was already gone.
func (r *LibraryRepository) DeleteMediaFile(ctx context.Context, id domain.MediaFileID) (bool, error) {
	if _, err := database.Tables(ctx, r.db).MediaFileEpisodes.Where(ant.Eq(&models.MediaFileEpisodes.MediaFileID, id)).Delete(ctx); err != nil {
		return false, err
	}
	deleted, err := database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.ID, id)).Delete(ctx)
	return deleted > 0, err
}

func (r *LibraryRepository) Files(ctx context.Context) ([]domain.StoredFile, error) {
	return r.files(ctx)
}

func (r *LibraryRepository) StoredFilesForTitle(ctx context.Context, title domain.TitleID) ([]domain.StoredFile, error) {
	return r.files(ctx, ant.Eq(&models.MediaFiles.TitleID, title))
}

func (r *LibraryRepository) FilesInRootFolder(ctx context.Context, id string) ([]domain.MediaFile, error) {
	files, err := r.files(ctx, ant.Eq(&models.MediaFiles.RootFolderID, id))
	return publicFiles(files), err
}

// files gives the files that meet the conditions, newest first.
func (r *LibraryRepository) files(ctx context.Context, conditions ...ant.Cond) ([]domain.StoredFile, error) {
	tables := database.Tables(ctx, r.db)
	rows, err := tables.MediaFiles.Where(conditions...).OrderByDesc(&models.MediaFiles.ImportedAt).ThenByDesc(&models.MediaFiles.ID).All(ctx)
	if err != nil || len(rows) == 0 {
		return []domain.StoredFile{}, err
	}
	roots, err := tables.RootFolders.All(ctx)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, root := range roots {
		paths[root.ID] = root.Path
	}
	ids := make([]domain.MediaFileID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	episodes, err := tables.MediaFileEpisodes.Where(ant.In(&models.MediaFileEpisodes.MediaFileID, ids...)).
		OrderBy(&models.MediaFileEpisodes.Season).ThenBy(&models.MediaFileEpisodes.Number).All(ctx)
	if err != nil {
		return nil, err
	}
	byFile := map[domain.MediaFileID][]domain.EpisodeRef{}
	for _, e := range episodes {
		byFile[e.MediaFileID] = append(byFile[e.MediaFileID], domain.EpisodeRef{Episode: e.EpisodeID, Season: e.Season, Number: e.Number})
	}
	files := make([]domain.StoredFile, 0, len(rows))
	for _, row := range rows {
		episodes := byFile[row.ID]
		if episodes == nil {
			episodes = []domain.EpisodeRef{}
		}
		f, err := models.FileRecord{MediaFileRow: *row, RootPath: paths[row.RootFolderID]}.Stored(episodes)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func (r *LibraryRepository) FileRow(ctx context.Context, id domain.MediaFileID) (domain.StoredFile, error) {
	files, err := r.files(ctx, ant.Eq(&models.MediaFiles.ID, id))
	if err != nil {
		return domain.StoredFile{}, err
	}
	if len(files) == 0 {
		return domain.StoredFile{}, ErrFileNotFound
	}
	return files[0], nil
}

func publicFiles(files []domain.StoredFile) []domain.MediaFile {
	out := make([]domain.MediaFile, 0, len(files))
	for _, f := range files {
		out = append(out, f.MediaFile)
	}
	return out
}

func (r *LibraryRepository) FilesForTitle(ctx context.Context, title domain.TitleID) ([]domain.MediaFile, error) {
	files, err := r.StoredFilesForTitle(ctx, title)
	return publicFiles(files), err
}

func (r *LibraryRepository) FilesForTitles(ctx context.Context, titles []domain.TitleID, f domain.FileFilter) ([]domain.MediaFile, error) {
	if len(titles) == 0 {
		return []domain.MediaFile{}, nil
	}
	conditions := []ant.Cond{ant.In(&models.MediaFiles.TitleID, titles...)}
	if f.Transcoded != nil {
		conditions = append(conditions, ant.Eq(&models.MediaFiles.Transcoded, *f.Transcoded))
	}
	files, err := r.files(ctx, conditions...)
	if err != nil {
		return nil, err
	}
	position := make(map[domain.TitleID]int, len(titles))
	for i, title := range titles {
		position[title] = i
	}
	slices.SortStableFunc(files, func(a, b domain.StoredFile) int {
		return cmp.Compare(position[a.Title], position[b.Title])
	})
	return publicFiles(files), nil
}

func (r *LibraryRepository) FileForEpisode(ctx context.Context, ep domain.EpisodeID) (domain.MediaFile, error) {
	ofEpisode := database.Tables(ctx, r.db).MediaFileEpisodes.Where(ant.Eq(&models.MediaFileEpisodes.EpisodeID, ep))
	files, err := r.files(ctx, ant.InSub(&models.MediaFiles.ID, ant.SubOf(ofEpisode, &models.MediaFileEpisodes.MediaFileID)))
	if err != nil {
		return domain.MediaFile{}, err
	}
	if len(files) == 0 {
		return domain.MediaFile{}, ErrFileNotFound
	}
	return files[0].MediaFile, nil
}

func (r *LibraryRepository) File(ctx context.Context, id domain.MediaFileID) (domain.MediaFile, error) {
	f, err := r.FileRow(ctx, id)
	return f.MediaFile, err
}

func (r *LibraryRepository) SourceForProcessing(ctx context.Context, id domain.MediaFileID) (domain.ProcessingSource, error) {
	f, err := r.FileRow(ctx, id)
	if err != nil {
		return domain.ProcessingSource{}, err
	}
	return domain.ProcessingSource{
		Path:       f.Path,
		ETag:       f.ETag,
		Size:       f.Size,
		StagingDir: filepath.Join(f.RootFolder, StagingDirName),
		MediaInfo:  f.MediaInfo,
	}, nil
}

func (r *LibraryRepository) AvailableEpisodes(ctx context.Context, title domain.TitleID) ([]domain.EpisodeID, error) {
	available := database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.TitleID, title), ant.IsNotNull(&models.MediaFiles.AvailableAt))
	refs, err := database.Tables(ctx, r.db).MediaFileEpisodes.
		Where(ant.InSub(&models.MediaFileEpisodes.MediaFileID, ant.SubOf(available, &models.MediaFiles.ID))).
		OrderBy(&models.MediaFileEpisodes.Season).ThenBy(&models.MediaFileEpisodes.Number).All(ctx)
	if err != nil {
		return nil, err
	}
	episodes := make([]domain.EpisodeID, 0, len(refs))
	for _, ref := range refs {
		if !slices.Contains(episodes, ref.EpisodeID) {
			episodes = append(episodes, ref.EpisodeID)
		}
	}
	return episodes, nil
}

// TitleFiles is what one title's files cover.
type TitleFiles struct {
	SizeBytes int64
	// Episodes maps each episode with a file to whether one of its files is available.
	Episodes map[domain.EpisodeID]bool
}

type titleSize struct {
	TitleID domain.TitleID
	Size    int64
}

type episodeFiles struct {
	TitleID   domain.TitleID
	EpisodeID domain.EpisodeID
	Available int64
}

var (
	titleSizes       = ant.Fields[titleSize]()
	episodesOfTitles = ant.Fields[episodeFiles]()
)

// FilesOfTitles returns what each listed title's files cover. Titles without files are absent.
func (r *LibraryRepository) FilesOfTitles(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID]TitleFiles, error) {
	covered := map[domain.TitleID]TitleFiles{}
	if len(titles) == 0 {
		return covered, nil
	}
	ofTitles := ant.In(&models.MediaFiles.TitleID, titles...)
	sizes, err := ant.Project[titleSize](database.Tables(ctx, r.db).MediaFiles.Where(ofTitles).GroupBy(&models.MediaFiles.TitleID),
		ant.Into(&titleSizes.TitleID, &models.MediaFiles.TitleID),
		ant.IntoExpr(&titleSizes.Size, ant.Sum(&models.MediaFiles.Size)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range sizes {
		covered[s.TitleID] = TitleFiles{SizeBytes: s.Size, Episodes: map[domain.EpisodeID]bool{}}
	}
	byTitle := database.Tables(ctx, r.db).MediaFileEpisodes.Query().
		JoinOn[models.MediaFileRow](ant.EqCol(&models.MediaFiles.ID, &models.MediaFileEpisodes.MediaFileID)).
		Where(ofTitles).GroupBy(&models.MediaFiles.TitleID)
	episodes, err := ant.Project[episodeFiles](ant.Then(byTitle, &models.MediaFileEpisodes.EpisodeID),
		ant.Into(&episodesOfTitles.TitleID, &models.MediaFiles.TitleID),
		ant.Into(&episodesOfTitles.EpisodeID, &models.MediaFileEpisodes.EpisodeID),
		ant.IntoExpr(&episodesOfTitles.Available, ant.CountNonNull(&models.MediaFiles.AvailableAt)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range episodes {
		files, ok := covered[e.TitleID]
		if !ok {
			files = TitleFiles{Episodes: map[domain.EpisodeID]bool{}}
			covered[e.TitleID] = files
		}
		files.Episodes[e.EpisodeID] = e.Available > 0
	}
	return covered, nil
}

var (
	ErrFileNotFound       = apperr.New(apperr.KindNotFound, "file_not_found", "no such media file")
	ErrRootFolderNotFound = apperr.New(apperr.KindNotFound, "root_folder_not_found", "no such root folder")
	// ErrNoRootFolder stops an import, which then tells the user what to add.
	ErrNoRootFolder = errors.New("library: no root folder for this kind of title")
)

// RootFolders lists every root folder, oldest first.
func (r *LibraryRepository) RootFolders(ctx context.Context) ([]domain.RootFolder, error) {
	rows, err := database.Tables(ctx, r.db).RootFolders.OrderBy(&models.RootFolders.CreatedAt).ThenBy(&models.RootFolders.ID).All(ctx)
	if err != nil {
		return nil, err
	}
	folders := make([]domain.RootFolder, 0, len(rows))
	for _, row := range rows {
		folders = append(folders, row.Folder())
	}
	return folders, nil
}

// HasRootFolder says if imports have a place to go to. The setup wizard asks for it.
func (r *LibraryRepository) HasRootFolder(ctx context.Context) (bool, error) {
	folders, err := r.RootFolders(ctx)
	return len(folders) > 0, err
}

// FolderUse is what a root folder holds: titles with tracked files, and folders in scan review.
type FolderUse struct {
	Titles  int
	Reviews int
}

type folderCount struct {
	RootFolderID string
	Count        int64
}

var folderCounts = ant.Fields[folderCount]()

// RootFolderUse counts the use of each root folder by its ID. A folder with no use is absent.
func (r *LibraryRepository) RootFolderUse(ctx context.Context) (map[string]FolderUse, error) {
	titles, err := ant.Project[folderCount](database.Tables(ctx, r.db).MediaFiles.GroupBy(&models.MediaFiles.RootFolderID),
		ant.Into(&folderCounts.RootFolderID, &models.MediaFiles.RootFolderID),
		ant.IntoExpr(&folderCounts.Count, ant.CountDistinct(&models.MediaFiles.TitleID)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	reviews, err := ant.Project[folderCount](database.Tables(ctx, r.db).ScanFolders.GroupBy(&models.ScanFolders.RootFolderID),
		ant.Into(&folderCounts.RootFolderID, &models.ScanFolders.RootFolderID),
		ant.IntoExpr(&folderCounts.Count, ant.Count()),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	use := map[string]FolderUse{}
	for _, c := range titles {
		use[c.RootFolderID] = FolderUse{Titles: int(c.Count)}
	}
	for _, c := range reviews {
		use[c.RootFolderID] = FolderUse{Titles: use[c.RootFolderID].Titles, Reviews: int(c.Count)}
	}
	return use, nil
}

// RootFolderFor is the oldest root folder of a kind; imports go there.
func (r *LibraryRepository) RootFolderFor(ctx context.Context, kind domain.MediaKind) (domain.RootFolder, error) {
	row, err := one(database.Tables(ctx, r.db).RootFolders.Where(ant.Eq(&models.RootFolders.Kind, kind)).
		OrderBy(&models.RootFolders.CreatedAt).ThenBy(&models.RootFolders.ID).First(ctx))
	return row.Folder(), named(err, ErrNoRootFolder)
}

func (r *LibraryRepository) InsertRootFolder(ctx context.Context, f domain.RootFolder, at time.Time) error {
	return database.Tables(ctx, r.db).RootFolders.Insert(ctx, &models.RootFolderRow{ID: f.ID, Kind: f.Kind, Path: f.Path, DeviceID: f.Device, CreatedAt: at})
}

// DeleteRootFolder deletes a root folder and its folders in scan review.
func (r *LibraryRepository) DeleteRootFolder(ctx context.Context, id string) error {
	deleted, err := database.Tables(ctx, r.db).RootFolders.Where(ant.Eq(&models.RootFolders.ID, id)).Delete(ctx)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrRootFolderNotFound
	}
	return only(database.Tables(ctx, r.db).ScanFolders.Where(ant.Eq(&models.ScanFolders.RootFolderID, id)).Delete(ctx))
}

// UnstampedFiles are the files whose ETag a migration cleared because the formula changed.
func (r *LibraryRepository) UnstampedFiles(ctx context.Context) ([]domain.StoredFile, error) {
	return r.files(ctx, unstamped)
}

var unstamped = ant.Eq(&models.MediaFiles.ETag, "")

func (r *LibraryRepository) StampFile(ctx context.Context, id domain.MediaFileID, etag string) error {
	return only(database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.ID, id), unstamped).Update(ctx, ant.Set(&models.MediaFiles.ETag, etag)))
}

// SaveTranscode records the path, size, streams and ETag that the transcode gave f.
func (r *LibraryRepository) SaveTranscode(ctx context.Context, f domain.StoredFile, originalSize int64, at time.Time) error {
	info, err := json.Marshal(f.MediaInfo)
	if err != nil {
		return err
	}
	return only(database.Tables(ctx, r.db).MediaFiles.Where(ant.Eq(&models.MediaFiles.ID, f.ID)).Update(ctx,
		ant.Set(&models.MediaFiles.Path, f.Path),
		ant.Set(&models.MediaFiles.Size, f.Size),
		ant.Set(&models.MediaFiles.MediaInfo, string(info)),
		ant.Set(&models.MediaFiles.ETag, f.ETag),
		ant.Set(&models.MediaFiles.Transcoded, true),
		ant.Set(&models.MediaFiles.TranscodedAt, &at),
		ant.SetExpr(&models.MediaFiles.OriginalSize, ant.Coalesce(&models.MediaFiles.OriginalSize, &originalSize)),
	))
}
