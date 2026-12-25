package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

type ImportRow struct {
	DownloadID  domain.DownloadID `gorm:"primaryKey"`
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

func (ImportRow) TableName() string { return "library_imports" }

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
	SourceKey domain.SourceKey   `gorm:"primaryKey"`
	MediaFile domain.MediaFileID `gorm:"column:media_file_id"`
}

func (LibraryImportSourceRow) TableName() string { return "library_import_sources" }

type RootFolderRow struct {
	ID        string `gorm:"primaryKey"`
	Kind      domain.MediaKind
	Path      string
	DeviceID  uint64
	CreatedAt time.Time
}

func (RootFolderRow) TableName() string { return "library_root_folders" }

type MediaFileRow struct {
	ID           domain.MediaFileID `gorm:"primaryKey"`
	TitleID      domain.TitleID
	RootFolderID string
	Path         string
	Size         int64
	Quality      string
	ReleaseName  string
	OSHash       string `gorm:"column:os_hash"`
	MediaInfo    string
	ETag         string `gorm:"column:etag"`
	Origin       domain.Origin
	ImportedAt   time.Time
	DownloadID   *domain.DownloadID
	InfoHash     string
	Transcoded   bool
	TranscodedAt *time.Time
	OriginalSize *int64
	AvailableAt  *time.Time
}

func (MediaFileRow) TableName() string { return "library_media_files" }

type MediaFileEpisodeRow struct {
	MediaFileID domain.MediaFileID `gorm:"primaryKey"`
	EpisodeID   domain.EpisodeID   `gorm:"primaryKey"`
	Season      int
	Number      int
}

func (MediaFileEpisodeRow) TableName() string { return "library_media_file_episodes" }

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
	Path         string `gorm:"primaryKey"`
	RootFolderID string
	Kind         domain.MediaKind
	Status       domain.ScanFolderStatus
	TitleID      *domain.TitleID
	FoundAt      time.Time
	UpdatedAt    time.Time
}

func (ScanFolderRow) TableName() string { return "library_scan_folders" }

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
	MediaFileID  domain.MediaFileID `gorm:"primaryKey"`
	UserID       string             `gorm:"primaryKey"`
	Played       bool
	PlayCount    int
	LastPlayedAt *time.Time
}

func (WatchRow) TableName() string { return "library_watch_history" }

type KeepRow struct {
	TitleID domain.TitleID `gorm:"primaryKey"`
	Season  int            `gorm:"primaryKey"`
	KeptAt  time.Time
}

func (KeepRow) TableName() string { return "library_storage_keeps" }
