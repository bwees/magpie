package events

import (
	"magpie/internal/domain"
)

const (
	TypeFileImported          = "library.FileImported"
	TypeImportFailed          = "library.ImportFailed"
	TypeImportRemoved         = "library.ImportRemoved"
	TypeFileTranscoded        = "library.FileTranscoded"
	TypeFileDeleted           = "library.FileDeleted"
	TypeFileRenamed           = "library.FileRenamed"
	TypeItemAvailable         = "library.ItemAvailable"
	TypeFolderFound           = "library.FolderFound"
	TypeTranscodeSwapRejected = "library.TranscodeSwapRejected"
)

type DeleteReason string

const (
	DeleteUpgraded     DeleteReason = "UPGRADED"
	DeleteRemoved      DeleteReason = "REMOVED"
	DeleteTitleRemoved DeleteReason = "TITLE_REMOVED"
	// DeleteRootFolderRemoved: Magpie stops tracking the file, which stays on disk.
	DeleteRootFolderRemoved DeleteReason = "ROOT_FOLDER_REMOVED"
)

func (DeleteReason) Values() []DeleteReason {
	return []DeleteReason{DeleteUpgraded, DeleteRemoved, DeleteTitleRemoved, DeleteRootFolderRemoved}
}

type SwapRejectReason string

const (
	SwapSourceChanged SwapRejectReason = "SOURCE_CHANGED"
	SwapHashMismatch  SwapRejectReason = "HASH_MISMATCH"
	SwapProbeFailed   SwapRejectReason = "PROBE_FAILED"
	SwapFileGone      SwapRejectReason = "FILE_GONE"
)

func (SwapRejectReason) Values() []SwapRejectReason {
	return []SwapRejectReason{SwapSourceChanged, SwapHashMismatch, SwapProbeFailed, SwapFileGone}
}

// Sidecar is a subtitle shipped in the release, already placed next to the video.
type Sidecar struct {
	Path     string          `json:"path"`
	Language domain.Language `json:"language"`
	Forced   bool            `json:"forced"`
	SDH      bool            `json:"sdh"`
}

// FileImported is published in the same transaction that inserts the media file row.
type FileImported struct {
	MediaFile   domain.MediaFileID  `json:"mediaFile"`
	Title       domain.TitleID      `json:"title"`
	Episodes    []domain.EpisodeRef `json:"episodes"`
	Path        string              `json:"path"`
	Quality     domain.Quality      `json:"quality"`
	ReleaseName string              `json:"releaseName"`
	OSHash      string              `json:"osHash"`
	Size        int64               `json:"size"`
	MediaInfo   domain.MediaInfo    `json:"mediaInfo"`
	// Replaces is informational: the file this upgrade replaced. Cleanup is driven by FileDeleted{UPGRADED}.
	Replaces *domain.MediaFileID `json:"replaces"`
	Download *domain.DownloadID  `json:"download"` // nil for scanned/migrated files
	Sidecars []Sidecar           `json:"sidecars"`
	Origin   domain.Origin       `json:"origin"` // DOWNLOAD | LIBRARY_SCAN | MIGRATION
}

func (FileImported) Type() string { return TypeFileImported }

func (FileImported) Recorded() bool { return true }

type ImportFailed struct {
	Download  domain.DownloadID `json:"download"`
	Reason    string            `json:"reason"`
	Retryable bool              `json:"retryable"`
	// Manual is set when the import waits for the user to map its files or remove it, so the download
	// must keep its data.
	Manual bool `json:"manual"`
}

func (ImportFailed) Type() string { return TypeImportFailed }

func (ImportFailed) Recorded() bool { return true }

// ImportRemoved is published when the user removes a failed or manual import (Remove & blocklist).
type ImportRemoved struct {
	Download    domain.DownloadID `json:"download"`
	Title       domain.TitleID    `json:"title"`
	ReleaseName string            `json:"releaseName"`
}

func (ImportRemoved) Type() string { return TypeImportRemoved }

func (ImportRemoved) Recorded() bool { return true }

type FileTranscoded struct {
	MediaFile domain.MediaFileID `json:"mediaFile"`
	Path      string             `json:"path"`
	OldSize   int64              `json:"oldSize"`
	NewSize   int64              `json:"newSize"`
}

func (FileTranscoded) Type() string { return TypeFileTranscoded }

func (FileTranscoded) Recorded() bool { return true }

// FileDeleted is the only cleanup signal for a removed file, whatever the reason.
type FileDeleted struct {
	MediaFile domain.MediaFileID  `json:"mediaFile"`
	Title     domain.TitleID      `json:"title"`
	Episodes  []domain.EpisodeRef `json:"episodes"`
	Path      string              `json:"path"`
	Reason    DeleteReason        `json:"reason"`
}

func (FileDeleted) Type() string { return TypeFileDeleted }

func (FileDeleted) Recorded() bool { return true }

// SidecarMove is one file that moved with a renamed video because it shares the video's basename.
type SidecarMove struct {
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
}

// FileRenamed is published in the same transaction that records a media file's new path.
type FileRenamed struct {
	MediaFile domain.MediaFileID  `json:"mediaFile"`
	Title     domain.TitleID      `json:"title"`
	Episodes  []domain.EpisodeRef `json:"episodes"` // the numbers after the rename
	OldPath   string              `json:"oldPath"`
	NewPath   string              `json:"newPath"`
	Sidecars  []SidecarMove       `json:"sidecars"`
}

func (FileRenamed) Type() string { return TypeFileRenamed }

func (FileRenamed) Recorded() bool { return true }

type ItemAvailable struct {
	Title        domain.TitleID     `json:"title"`
	Episodes     []domain.EpisodeID `json:"episodes"`
	JellyfinItem string             `json:"jellyfinItem"`
}

func (ItemAvailable) Type() string { return TypeItemAvailable }

func (ItemAvailable) Recorded() bool { return true }

type FolderFound struct {
	Path        string           `json:"path"`
	Kind        domain.MediaKind `json:"kind"`
	ParsedTitle string           `json:"parsedTitle"`
	Year        *int             `json:"year"`
	TmdbHint    *domain.TmdbID   `json:"tmdbHint"`
}

func (FolderFound) Type() string { return TypeFolderFound }

func (FolderFound) Recorded() bool { return true }

type TranscodeSwapRejected struct {
	Job       domain.JobID       `json:"job"`
	MediaFile domain.MediaFileID `json:"mediaFile"`
	Reason    SwapRejectReason   `json:"reason"`
	Detail    string             `json:"detail"`
}

func (TranscodeSwapRejected) Type() string { return TypeTranscodeSwapRejected }

func (TranscodeSwapRejected) Recorded() bool { return true }

// LibraryMessages lists every event this package declares, for the live schemas.
func LibraryMessages() []domain.Message {
	return []domain.Message{
		FileImported{}, ImportFailed{}, ImportRemoved{}, FileTranscoded{}, FileDeleted{}, FileRenamed{},
		ItemAvailable{}, FolderFound{}, TranscodeSwapRejected{},
	}
}
