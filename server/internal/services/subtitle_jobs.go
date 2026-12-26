package services

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

const (
	subtitleJobAttempts = 5
	// searchTimeout lets auto-sync decode the audio of a long video for each language of the file.
	searchTimeout = time.Hour
	// searchWorkers limits how many videos auto-sync decodes at a time, and keeps the shared workers free.
	searchWorkers = 2
	// passTimeout is for a pass over many files, each with a download and a sync.
	passTimeout = 6 * time.Hour
)

// SearchFile is a job: search a file's open tracks.
type SearchFile struct {
	MediaFile domain.MediaFileID    `json:"mediaFile"`
	Priority  domain.WantedPriority `json:"priority"`
}

// DrainDownloads is a job: download the candidates that waited for quota.
type DrainDownloads struct{}

// RecomputeWanted is a job: recompute the wanted tracks of one batch of files after After, of one title or of all.
type RecomputeWanted struct {
	Title *domain.TitleID    `json:"title"`
	After domain.MediaFileID `json:"after"`
}

// RemoveSidecars is a job: delete sidecar files no subtitle record points at any more.
type RemoveSidecars struct {
	Paths []string `json:"paths"`
}

// StoreWhisper is a job: move a Whisper result next to its video.
type StoreWhisper events.WhisperCompleted
