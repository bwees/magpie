package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/skudra-go/ant"
)

type ImportRow struct {
	DownloadID  domain.DownloadID
	TitleID     domain.TitleID
	ReleaseName string
	Status      domain.ImportStatus
	Attempts    int
	LastError   string
	Payload     string
	Files       string
	Mapping     *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (ImportRow) Configure(b *ant.ModelBuilder[ImportRow]) {
	b.Table("library_imports")
	b.Key(&Imports.DownloadID)
	b.NoTimestamps()
	b.Index(&Imports.Status).And(&Imports.UpdatedAt).Name("library_imports_status")
}

func (row ImportRow) Imp() (events.Import, error) {
	imp := events.Import{
		Download: row.DownloadID, Title: row.TitleID, ReleaseName: row.ReleaseName, Status: row.Status,
		Attempts: row.Attempts, LastError: row.LastError, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal([]byte(row.Payload), &imp.Payload); err != nil {
		return events.Import{}, fmt.Errorf("decoding the payload of import %s: %w", row.DownloadID, err)
	}
	if err := json.Unmarshal([]byte(row.Files), &imp.Files); err != nil {
		return events.Import{}, fmt.Errorf("decoding the files of import %s: %w", row.DownloadID, err)
	}
	if row.Mapping != nil {
		if err := json.Unmarshal([]byte(*row.Mapping), &imp.Mapping); err != nil {
			return events.Import{}, fmt.Errorf("decoding the mapping of import %s: %w", row.DownloadID, err)
		}
	}
	return imp, nil
}

type LibraryImportSourceRow struct {
	SourceKey domain.SourceKey
	MediaFile domain.MediaFileID `ant:"column=media_file_id"`
}

func (LibraryImportSourceRow) Configure(b *ant.ModelBuilder[LibraryImportSourceRow]) {
	b.Table("library_import_sources")
	b.Key(&LibraryImportSources.SourceKey)
}

type RootFolderRow struct {
	ID        string
	Kind      domain.MediaKind
	Path      string
	DeviceID  uint64
	CreatedAt time.Time
}

func (RootFolderRow) Configure(b *ant.ModelBuilder[RootFolderRow]) {
	b.Table("library_root_folders")
	b.NoTimestamps()
	b.Column(&RootFolders.Path).Unique()
}

type MediaFileRow struct {
	ID           domain.MediaFileID
	TitleID      domain.TitleID
	RootFolderID string
	Path         string
	Size         int64
	Quality      string
	ReleaseName  string
	OSHash       string
	MediaInfo    string
	ETag         string `ant:"column=etag"`
	Origin       domain.Origin
	ImportedAt   time.Time
	DownloadID   *domain.DownloadID
	InfoHash     string
	Transcoded   bool
	TranscodedAt *time.Time
	OriginalSize *int64
	AvailableAt  *time.Time
	// RenameProblem says why the last rename of the file did not work.
	RenameProblem string
}

func (MediaFileRow) Configure(b *ant.ModelBuilder[MediaFileRow]) {
	b.Table("library_media_files")
	b.Index(&MediaFiles.DownloadID).Name("library_media_files_download")
	b.Index(&MediaFiles.TitleID).And(&MediaFiles.ImportedAt).Name("library_media_files_title")
	b.ForeignKey(ant.F(&MediaFiles.RootFolderID)).References(ant.F(&RootFolders.ID)).NoIndex()
}

type MediaFileEpisodeRow struct {
	MediaFileID domain.MediaFileID
	EpisodeID   domain.EpisodeID
	Season      int
	Number      int
}

func (MediaFileEpisodeRow) Configure(b *ant.ModelBuilder[MediaFileEpisodeRow]) {
	b.Table("library_media_file_episodes")
	b.CompositeKey(ant.F(&MediaFileEpisodes.MediaFileID), ant.F(&MediaFileEpisodes.EpisodeID))
	b.Index(&MediaFileEpisodes.EpisodeID).Name("library_media_file_episodes_episode")
	b.ForeignKey(ant.F(&MediaFileEpisodes.MediaFileID)).References(ant.F(&MediaFiles.ID)).OnDelete(ant.Cascade).NoIndex()
}

// FileRecord is one media file row with its root folder's path.
type FileRecord struct {
	MediaFileRow
	RootPath string
}

func (row FileRecord) Stored(episodes []domain.EpisodeRef) (domain.StoredFile, error) {
	var quality domain.Quality
	if err := json.Unmarshal([]byte(row.Quality), &quality); err != nil {
		return domain.StoredFile{}, fmt.Errorf("decoding quality of media file %s: %w", row.ID, err)
	}
	var info domain.MediaInfo
	if err := json.Unmarshal([]byte(row.MediaInfo), &info); err != nil {
		return domain.StoredFile{}, fmt.Errorf("decoding media info of media file %s: %w", row.ID, err)
	}
	return domain.StoredFile{
		MediaFile: domain.MediaFile{
			ID: row.ID, Title: row.TitleID, Episodes: episodes, RootFolder: row.RootPath, Path: row.Path,
			Size: row.Size, Quality: quality, ReleaseName: row.ReleaseName, OSHash: row.OSHash, MediaInfo: info,
			Origin: row.Origin, Download: row.DownloadID, InfoHash: row.InfoHash, Transcoded: row.Transcoded,
			ImportedAt: row.ImportedAt, Available: row.AvailableAt != nil,
		},
		RootFolderID: row.RootFolderID,
		ETag:         row.ETag,
	}, nil
}

func (row RootFolderRow) Folder() domain.RootFolder {
	return domain.RootFolder{ID: row.ID, Kind: row.Kind, Path: row.Path, Device: row.DeviceID}
}

type ScanFolderRow struct {
	Path         string
	RootFolderID string
	Kind         domain.MediaKind
	Status       domain.ScanFolderStatus
	TitleID      *domain.TitleID
	FoundAt      time.Time
	UpdatedAt    time.Time
}

func (ScanFolderRow) Configure(b *ant.ModelBuilder[ScanFolderRow]) {
	b.Table("library_scan_folders")
	b.Key(&ScanFolders.Path)
	b.NoTimestamps()
	b.Check("library_scan_folders_status_check", "status IN ('FOUND', 'LINKED', 'IGNORED')")
}

// Merge combines two Jellyfin items with the same file, as when two libraries hold one folder. An undated
// play stays undated: it may be newer than the dated one.
func (w WatchRow) Merge(other WatchRow) WatchRow {
	if w.MediaFileID == "" {
		return other
	}
	w.Played = w.Played || other.Played
	w.PlayCount = max(w.PlayCount, other.PlayCount)
	switch {
	case w.LastPlayedAt == nil || other.LastPlayedAt == nil:
		w.LastPlayedAt = nil
	case other.LastPlayedAt.After(*w.LastPlayedAt):
		w.LastPlayedAt = other.LastPlayedAt
	}
	return w
}

type WatchRow struct {
	MediaFileID  domain.MediaFileID
	UserID       string
	Played       bool
	PlayCount    int
	LastPlayedAt *time.Time
}

func (WatchRow) Configure(b *ant.ModelBuilder[WatchRow]) {
	b.Table("library_watch_history")
	b.CompositeKey(ant.F(&WatchHistory.MediaFileID), ant.F(&WatchHistory.UserID))
	b.ForeignKey(ant.F(&WatchHistory.MediaFileID)).References(ant.F(&MediaFiles.ID)).OnDelete(ant.Cascade).NoIndex()
}

type KeepRow struct {
	TitleID domain.TitleID
	Season  int
	KeptAt  time.Time
}

func (KeepRow) Configure(b *ant.ModelBuilder[KeepRow]) {
	b.Table("library_storage_keeps")
	b.CompositeKey(ant.F(&StorageKeeps.TitleID), ant.F(&StorageKeeps.Season))
}
