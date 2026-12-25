package dtos

import (
	"time"

	"magpie/internal/domain"
)

type ListMediaFilesRequest struct {
	Title  domain.TitleID   `query:"title" doc:"One title's files"`
	Titles []domain.TitleID `query:"titles" maxItems:"500" doc:"Several titles' files, at most 500 titles"`
	// Transcoded only narrows the files of several titles.
	Transcoded *bool `query:"transcoded" doc:"With titles: only transcoded (true) or not transcoded (false) files"`
	User       domain.Principal
}

func (in ListMediaFilesRequest) Validate() error {
	if (in.Title == "") == (len(in.Titles) == 0) {
		return domain.ErrTitleRequired
	}
	return nil
}

type CoverageRequest struct {
	Titles []domain.TitleID    `query:"titles" maxItems:"500" doc:"Title IDs, at most 500"`
	Sort   domain.CoverageSort `query:"sort" doc:"MISSING puts the most missing wanted episodes first; left out keeps the input order"`
}

type LibraryFileByID struct {
	ID   domain.MediaFileID `path:"id"`
	User domain.Principal
}

type RootFolderByID struct {
	ID string `path:"id"`
}

type ListImportsRequest struct {
	Statuses []domain.ImportStatus `query:"status" required:"true" doc:"Only these statuses"`
}

type ImportByDownload struct {
	Download domain.DownloadID `path:"downloadId"`
}

type StreamResponse struct {
	Index       int               `json:"index"`
	Kind        domain.StreamKind `json:"kind"`
	Codec       string            `json:"codec"`
	Language    domain.Language   `json:"language"`
	Forced      bool              `json:"forced"`
	Default     bool              `json:"default"`
	Image       bool              `json:"image"`
	Channels    int               `json:"channels"`
	BitDepth    int               `json:"bitDepth"`
	BitrateKbps int               `json:"bitrateKbps"`
}

type MediaInfoResponse struct {
	Container       string           `json:"container"`
	DurationSeconds int64            `json:"durationSeconds"`
	BitrateKbps     int              `json:"bitrateKbps"`
	Width           int              `json:"width"`
	Height          int              `json:"height"`
	HDR             domain.HDRFormat `json:"hdr"`
	Streams         []StreamResponse `json:"streams"`
}

type EpisodeRefResponse struct {
	Episode domain.EpisodeID `json:"episode"`
	Season  int              `json:"season"`
	Number  int              `json:"number"`
}

// MediaFileResponse is one file of the title page's Files tab.
type MediaFileResponse struct {
	ID          domain.MediaFileID   `json:"id"`
	Title       domain.TitleID       `json:"title"`
	Episodes    []EpisodeRefResponse `json:"episodes"`
	RootFolder  string               `json:"rootFolder"`
	Path        string               `json:"path"`
	Size        int64                `json:"size"`
	Quality     domain.Quality       `json:"quality"`
	ReleaseName string               `json:"releaseName"`
	MediaInfo   MediaInfoResponse    `json:"mediaInfo"`
	Origin      domain.Origin        `json:"origin"`
	Download    *domain.DownloadID   `json:"download,omitzero"`
	Transcoded  bool                 `json:"transcoded"`
	ImportedAt  time.Time            `json:"importedAt"`
	Available   bool                 `json:"available"`
	// RenameProblem says why the file kept its old name after an episode-group change.
	RenameProblem string `json:"renameProblem,omitzero"`
}

// TitleCoverageResponse is one series row's coverage on the TV page.
type TitleCoverageResponse struct {
	Title             domain.TitleID `json:"title"`
	EpisodesWanted    int            `json:"episodesWanted"`
	EpisodesWithFile  int            `json:"episodesWithFile"`
	EpisodesAvailable int            `json:"episodesAvailable"`
	SizeBytes         int64          `json:"sizeBytes"`
}

// RootFolderResponse is a root folder with its hardlink check result.
type RootFolderResponse struct {
	ID   string           `json:"id"`
	Kind domain.MediaKind `json:"kind"`
	Path string           `json:"path"`
	// Link is HARDLINK (same filesystem as the downloads), COPY or UNKNOWN.
	Link domain.LinkMode `json:"link"`
	// TitleCount is how many titles have tracked files in the folder. Removal stops tracking these files.
	TitleCount int `json:"titleCount"`
	// ReviewCount is how many of its folders wait in scan review. Removal deletes these records.
	ReviewCount int `json:"reviewCount"`
}

type AddRootFolderRequest struct {
	Kind domain.MediaKind `json:"kind"`
	Path string           `json:"path"`
}

type HardlinkCheckResponse struct {
	// DownloadPath is qBittorrent's download folder as Magpie sees it; "" when unknown.
	DownloadPath string               `json:"downloadPath"`
	RootFolders  []RootFolderResponse `json:"rootFolders"`
	// Problem says why the result is UNKNOWN.
	Problem string `json:"problem,omitzero"`
}

type ImportFileResponse struct {
	Path     string               `json:"path"`
	Size     int64                `json:"size"`
	Kind     domain.FileKind      `json:"kind"`
	Sample   bool                 `json:"sample"`
	Episodes []EpisodeRefResponse `json:"episodes"`
}

type ImportEpisodeResponse struct {
	ID     domain.EpisodeID `json:"id"`
	Season int              `json:"season"`
	Number int              `json:"number"`
	Name   string           `json:"name"`
}

// ImportResponse is one row of Activity → Imports.
type ImportResponse struct {
	Download    domain.DownloadID `json:"download"`
	Title       domain.TitleID    `json:"title"`
	TitleName   string            `json:"titleName"`
	Kind        domain.MediaKind  `json:"kind"`
	ReleaseName string            `json:"releaseName"`
	// Status is PENDING, IMPORTED, FAILED, MANUAL or REMOVED.
	Status    domain.ImportStatus  `json:"status"`
	Reason    string               `json:"reason"`
	Attempts  int                  `json:"attempts"`
	Files     []ImportFileResponse `json:"files"`
	UpdatedAt time.Time            `json:"updatedAt"`
	// Episodes are the series' episodes for the mapping picker; empty for a movie.
	Episodes []ImportEpisodeResponse `json:"episodes"`
}

type FileMappingRequest struct {
	Path string `json:"path"`
	// Episodes are the episodes the video holds; empty for a movie.
	Episodes []domain.EpisodeID `json:"episodes"`
}

// ManualImportRequest imports the listed videos as the given episodes; videos left out are skipped.
type ManualImportRequest struct {
	ImportByDownload
	Files []FileMappingRequest `json:"files"`
}
