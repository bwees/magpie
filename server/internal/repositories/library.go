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
	"gorm.io/gorm"
)

const (
	// StagingDirName is the folder under each root that holds transcoded files until Library swaps them.
	StagingDirName = ".magpie-staging"

	NewestFirst   = "imported_at DESC, id DESC"
	EpisodeOrder  = "season, number"
	rootFolderAge = "created_at, id"
)

// LibraryRepository stores media files, imports and root folders.
type LibraryRepository struct {
	db *database.DB
}

func NewLibraryRepository(d *database.DB) *LibraryRepository {
	return &LibraryRepository{db: d}
}

func InsertMediaFile(tx *gorm.DB, f domain.StoredFile) error {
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
	if err := tx.Create(&row).Error; err != nil {
		return err
	}
	for _, ref := range f.Episodes {
		episode := models.MediaFileEpisodeRow{MediaFileID: f.ID, EpisodeID: ref.Episode, Season: ref.Season, Number: ref.Number}
		if err := tx.Create(&episode).Error; err != nil {
			return err
		}
	}
	return nil
}

func records(q *gorm.DB, where string, args ...any) ([]models.FileRecord, error) {
	var rows []models.MediaFileRow
	if err := q.Where(where, args...).Order(NewestFirst).Find(&rows).Error; err != nil {
		return nil, err
	}
	var roots []models.RootFolderRow
	if err := q.Find(&roots).Error; err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, root := range roots {
		paths[root.ID] = root.Path
	}
	records := make([]models.FileRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, models.FileRecord{MediaFileRow: row, RootPath: paths[row.RootFolderID]})
	}
	return records, nil
}

func (r *LibraryRepository) Files(ctx context.Context, where string, args ...any) ([]domain.StoredFile, error) {
	return FilesIn(r.db.Conn(ctx), where, args...)
}

func FilesIn(q *gorm.DB, where string, args ...any) ([]domain.StoredFile, error) {
	rows, err := records(q, where, args...)
	if err != nil || len(rows) == 0 {
		return []domain.StoredFile{}, err
	}
	ids := make([]domain.MediaFileID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	var episodes []models.MediaFileEpisodeRow
	if err := q.Where("media_file_id IN ?", ids).Order(EpisodeOrder).Find(&episodes).Error; err != nil {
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
		f, err := row.Stored(episodes)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func (r *LibraryRepository) FileRow(ctx context.Context, id domain.MediaFileID) (domain.StoredFile, error) {
	files, err := r.Files(ctx, "id = ?", id)
	if err != nil {
		return domain.StoredFile{}, err
	}
	if len(files) == 0 {
		return domain.StoredFile{}, ErrFileNotFound
	}
	return files[0], nil
}

func PublicFiles(files []domain.StoredFile) []domain.MediaFile {
	out := make([]domain.MediaFile, 0, len(files))
	for _, f := range files {
		out = append(out, f.MediaFile)
	}
	return out
}

func (r *LibraryRepository) FilesForTitle(ctx context.Context, title domain.TitleID) ([]domain.MediaFile, error) {
	files, err := r.Files(ctx, "title_id = ?", title)
	return PublicFiles(files), err
}

func (r *LibraryRepository) FilesForTitles(ctx context.Context, titles []domain.TitleID, f domain.FileFilter) ([]domain.MediaFile, error) {
	if len(titles) == 0 {
		return []domain.MediaFile{}, nil
	}
	where, args := "title_id IN ?", []any{titles}
	if f.Transcoded != nil {
		where, args = where+" AND transcoded = ?", append(args, *f.Transcoded)
	}
	files, err := r.Files(ctx, where, args...)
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
	return PublicFiles(files), nil
}

func (r *LibraryRepository) FileForEpisode(ctx context.Context, ep domain.EpisodeID) (domain.MediaFile, error) {
	files, err := r.Files(ctx, "id IN (?)", r.db.Conn(ctx).Model(&models.MediaFileEpisodeRow{}).Select("media_file_id").Where("episode_id = ?", ep))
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
	var refs []models.MediaFileEpisodeRow
	err := r.db.Conn(ctx).Table("library_media_file_episodes AS e").
		Select("DISTINCT e.episode_id, e.season, e.number").
		Joins("JOIN library_media_files AS f ON f.id = e.media_file_id").
		Where("f.title_id = ? AND f.available_at IS NOT NULL", title).
		Order("e.season, e.number").Find(&refs).Error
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

// FilesOfTitles returns what each listed title's files cover. Titles without files are absent.
func (r *LibraryRepository) FilesOfTitles(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID]TitleFiles, error) {
	covered := map[domain.TitleID]TitleFiles{}
	if len(titles) == 0 {
		return covered, nil
	}
	var sizes []struct {
		TitleID domain.TitleID
		Size    int64
	}
	err := r.db.Conn(ctx).Model(&models.MediaFileRow{}).Select("title_id, SUM(size) AS size").
		Where("title_id IN ?", titles).Group("title_id").Scan(&sizes).Error
	if err != nil {
		return nil, err
	}
	for _, s := range sizes {
		covered[s.TitleID] = TitleFiles{SizeBytes: s.Size, Episodes: map[domain.EpisodeID]bool{}}
	}
	var episodes []struct {
		TitleID   domain.TitleID
		EpisodeID domain.EpisodeID
		Available bool
	}
	err = r.db.Conn(ctx).Table("library_media_file_episodes AS e").
		Joins("JOIN library_media_files AS f ON f.id = e.media_file_id").
		Select("f.title_id AS title_id, e.episode_id AS episode_id, MAX(f.available_at IS NOT NULL) AS available").
		Where("f.title_id IN ?", titles).Group("f.title_id, e.episode_id").Scan(&episodes).Error
	if err != nil {
		return nil, err
	}
	for _, e := range episodes {
		files, ok := covered[e.TitleID]
		if !ok {
			files = TitleFiles{Episodes: map[domain.EpisodeID]bool{}}
			covered[e.TitleID] = files
		}
		files.Episodes[e.EpisodeID] = e.Available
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
	var rows []models.RootFolderRow
	if err := r.db.Conn(ctx).Order(rootFolderAge).Find(&rows).Error; err != nil {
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

// RootFolderUse counts the use of each root folder by its ID. A folder with no use is absent.
func (r *LibraryRepository) RootFolderUse(ctx context.Context) (map[string]FolderUse, error) {
	type count struct {
		RootFolderID string
		N            int
	}
	var titles, reviews []count
	conn := r.db.Conn(ctx)
	if err := conn.Model(&models.MediaFileRow{}).Select("root_folder_id, COUNT(DISTINCT title_id) AS n").
		Group("root_folder_id").Scan(&titles).Error; err != nil {
		return nil, err
	}
	if err := conn.Model(&models.ScanFolderRow{}).Select("root_folder_id, COUNT(*) AS n").
		Group("root_folder_id").Scan(&reviews).Error; err != nil {
		return nil, err
	}
	use := map[string]FolderUse{}
	for _, c := range titles {
		u := use[c.RootFolderID]
		u.Titles = c.N
		use[c.RootFolderID] = u
	}
	for _, c := range reviews {
		u := use[c.RootFolderID]
		u.Reviews = c.N
		use[c.RootFolderID] = u
	}
	return use, nil
}

// RootFolderFor is the oldest root folder of a kind; imports go there.
func (r *LibraryRepository) RootFolderFor(ctx context.Context, kind domain.MediaKind) (domain.RootFolder, error) {
	var rows []models.RootFolderRow
	if err := r.db.Conn(ctx).Where("kind = ?", kind).Order(rootFolderAge).Limit(1).Find(&rows).Error; err != nil {
		return domain.RootFolder{}, err
	}
	if len(rows) == 0 {
		return domain.RootFolder{}, ErrNoRootFolder
	}
	return rows[0].Folder(), nil
}

func InsertRootFolder(tx *gorm.DB, f domain.RootFolder, at time.Time) error {
	return tx.Create(&models.RootFolderRow{ID: f.ID, Kind: f.Kind, Path: f.Path, DeviceID: f.Device, CreatedAt: at}).Error
}
