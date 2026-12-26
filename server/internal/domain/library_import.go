package domain

import (
	"time"
)

type ImportRootFolder struct {
	Source SourceKey
	Kind   MediaKind
	Path   string // after path rewrite
}

type ImportMediaFile struct {
	Source       SourceKey
	Title        TitleID
	Episodes     []EpisodeID
	Path         string // after path rewrite
	Size         int64
	Quality      Quality // Magpie (Radarr) quality IDs
	ReleaseName  string  // *arr sceneName
	ReleaseGroup string
	Languages    []Language
	AddedAt      time.Time
	// Rename moves the file and its sidecars to the fixed naming under its root folder, when the user opted in.
	Rename bool
}
