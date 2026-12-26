package domain

import (
	"time"

	"github.com/bwees/gusset/apperr"
)

type MediaFile struct {
	ID          MediaFileID
	Title       TitleID
	Episodes    []EpisodeRef
	RootFolder  string
	Path        string
	Size        int64
	Quality     Quality
	ReleaseName string    // original grabbed release; empty for scanned files with no name
	OSHash      string    // OpenSubtitles hash of the original file
	MediaInfo   MediaInfo // streams, duration, HDR format, bitrate
	Origin      Origin
	Download    *DownloadID // source download, nil for scanned files
	InfoHash    string      // source torrent hash; "" if unknown (scan, some migrations)
	Transcoded  bool
	ImportedAt  time.Time
	Available   bool
}

// FileFilter narrows FilesForTitles. Transcoded nil keeps every file.
type FileFilter struct {
	Transcoded *bool
}

type ProcessingSource struct {
	Path       string // absolute, read-only for the caller
	ETag       string
	Size       int64
	StagingDir string // same filesystem as Path; caller may create files here only
	MediaInfo  MediaInfo
}

type StreamKind string

const (
	StreamVideo    StreamKind = "VIDEO"
	StreamAudio    StreamKind = "AUDIO"
	StreamSubtitle StreamKind = "SUBTITLE"
)

func (StreamKind) Values() []StreamKind {
	return []StreamKind{StreamVideo, StreamAudio, StreamSubtitle}
}

type HDRFormat string

const (
	HDRNone        HDRFormat = "NONE"
	HDR10          HDRFormat = "HDR10"
	HDR10Plus      HDRFormat = "HDR10_PLUS"
	HDRDolbyVision HDRFormat = "DOLBY_VISION"
	HDRHLG         HDRFormat = "HLG"
)

func (HDRFormat) Values() []HDRFormat {
	return []HDRFormat{HDRNone, HDR10, HDR10Plus, HDRDolbyVision, HDRHLG}
}

// MediaInfo is what ffprobe reported for a file.
type MediaInfo struct {
	Container   string    `json:"container"`
	Duration    Duration  `json:"duration"`
	BitrateKbps int       `json:"bitrateKbps"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	HDR         HDRFormat `json:"hdr"`
	Streams     []Stream  `json:"streams"`
}

type Stream struct {
	Index       int        `json:"index"` // source stream index, as ffprobe numbers it
	Kind        StreamKind `json:"kind"`
	Codec       string     `json:"codec"`
	Language    Language   `json:"language"` // "und" when untagged
	Forced      bool       `json:"forced"`
	Default     bool       `json:"default"`
	Image       bool       `json:"image"` // image subtitle (PGS/VobSub); false for text
	Channels    int        `json:"channels"`
	BitDepth    int        `json:"bitDepth"`
	BitrateKbps int        `json:"bitrateKbps"`
	// StartTime is ffprobe's start_time. Audio that starts after the video shifts Whisper's cues.
	StartTime Duration `json:"startTime"`
}

// ErrTitleRequired rejects a list of files for no title, or for one title and several titles at once.
var ErrTitleRequired = apperr.New(apperr.KindInvalid, "title_required", "pass either one title or a list of titles")

// StoredFile is a media file as Library keeps it: the file plus its root folder's ID and its ETag.
type StoredFile struct {
	MediaFile
	RootFolderID string
	ETag         string
}

// RootFolder is a library folder Library imports into.
type RootFolder struct {
	ID     string
	Kind   MediaKind
	Path   string
	Device uint64
}

// CoverageSort orders Coverage's rows.
type CoverageSort string

func (CoverageSort) Values() []CoverageSort { return []CoverageSort{CoverageSortMissing} }

const (
	// CoverageSortInput keeps the input order.
	CoverageSortInput CoverageSort = ""
	// CoverageSortMissing puts the most missing episodes first; ties keep the input order.
	CoverageSortMissing CoverageSort = "MISSING"
)
