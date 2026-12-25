package domain

import (
	"time"
)

// ImportKind is the timeline event a Sonarr/Radarr history row becomes.
type ImportKind string

const (
	ImportGrabbed        ImportKind = "GRABBED"
	ImportImported       ImportKind = "IMPORTED"
	ImportDownloadFailed ImportKind = "DOWNLOAD_FAILED"
	ImportFileDeleted    ImportKind = "FILE_DELETED"
)

// ImportTimelineEvent is one Sonarr/Radarr history row, already linked to Magpie IDs.
type ImportTimelineEvent struct {
	Source      SourceKey // "sonarr:history:812"
	Title       TitleID
	Episodes    []EpisodeID // empty for movies
	Kind        ImportKind
	ReleaseName string
	Reason      string // failure or deletion reason, when the row has one
	At          time.Time
}
