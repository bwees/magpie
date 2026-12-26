package events

import (
	"time"

	"magpie/internal/domain"
)

// Import is the import of one download.
type Import struct {
	Download    domain.DownloadID
	Title       domain.TitleID
	ReleaseName string
	Status      domain.ImportStatus
	Attempts    int
	LastError   string
	Payload     DownloadCompleted
	Files       []domain.ImportFile
	// Mapping is the user's file → episodes choice; nil for an automatic import.
	Mapping   []domain.FileMapping
	CreatedAt time.Time
	UpdatedAt time.Time
}
