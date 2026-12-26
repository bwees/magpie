package domain

// ImportStatus is where the import of one download stands.
type ImportStatus string

const (
	ImportPending         ImportStatus = "PENDING"
	LibraryImportImported ImportStatus = "IMPORTED"
	// ImportFailed: the files couldn't be read or placed, even after retries.
	ImportFailed ImportStatus = "FAILED"
	// ImportManual: a video couldn't be matched to an episode, so nothing was imported.
	ImportManual ImportStatus = "MANUAL"
	// ImportRemoved: the user removed a failed or manual import, and Acquisition was told to drop its download.
	ImportRemoved ImportStatus = "REMOVED"
)

func (ImportStatus) Values() []ImportStatus {
	return []ImportStatus{ImportPending, LibraryImportImported, ImportFailed, ImportManual, ImportRemoved}
}

// ImportFile is one video or subtitle of a download, as the last attempt saw it.
type ImportFile struct {
	Path string   `json:"path"`
	Size int64    `json:"size"`
	Kind FileKind `json:"kind"`
	// Sample is set for a video too short for its title.
	Sample bool `json:"sample"`
	// Episodes the attempt matched the video to; empty when it couldn't.
	Episodes []EpisodeRef `json:"episodes"`
}

// FileMapping imports one video of a download as the given episodes; a movie's video has none.
type FileMapping struct {
	Path     string      `json:"path"`
	Episodes []EpisodeID `json:"episodes"`
}
