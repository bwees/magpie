package domain

import (
	"time"

	"github.com/bwees/gusset/apperr"
)

// SubtitleSource says where a subtitle came from.
type SubtitleSource string

const (
	SourceEmbedded SubtitleSource = "EMBEDDED"
	SourceRelease  SubtitleSource = "RELEASE"
	SourceProvider SubtitleSource = "PROVIDER"
	SourceWhisper  SubtitleSource = "WHISPER"
)

func (SubtitleSource) Values() []SubtitleSource {
	return []SubtitleSource{SourceEmbedded, SourceRelease, SourceProvider, SourceWhisper}
}

// CoverageStatus is a wanted language's state for one file. Searching and waiting for Whisper read as pending.
type CoverageStatus string

const (
	CoverageSatisfied CoverageStatus = "SATISFIED"
	CoveragePending   CoverageStatus = "PENDING"
	CoverageMissing   CoverageStatus = "MISSING"
)

func (CoverageStatus) Values() []CoverageStatus {
	return []CoverageStatus{CoverageSatisfied, CoveragePending, CoverageMissing}
}

type Subtitle struct {
	Language Language
	Forced   bool
	SDH      bool
	Source   SubtitleSource
	Score    *int // percent of max, PROVIDER only
	Synced   bool
	Path     string // empty for EMBEDDED
}

type LanguageCoverage struct {
	Language Language
	Forced   bool
	Status   CoverageStatus
	Source   *SubtitleSource // set when Status is CoverageSatisfied
}

type SubtitleQuota struct {
	Remaining int
	ResetAt   time.Time
}

// SubtitleCandidate is one OpenSubtitles search result, with the attributes scoring needs. Tmdb and Imdb identify
// the movie, or the series for an episode.
type SubtitleCandidate struct {
	FileID            int64
	Language          Language
	ReleaseName       string
	HashMatch         bool // moviehash_match
	HearingImpaired   bool
	Forced            bool // foreign_parts_only
	MachineTranslated bool
	AITranslated      bool
	Tmdb              TmdbID
	Imdb              string
	Year              int
	Season            int
	Episode           int
	FPS               float64
}

// SubtitleID identifies one stored subtitle.
type SubtitleID string

// PendingDownload is an accepted candidate stored on a wanted row until the quota resets.
type PendingDownload struct {
	Candidate SubtitleCandidate `json:"candidate"`
	Score     SubtitleScore     `json:"score"`
}

var (
	ErrNotFound            = apperr.New(apperr.KindNotFound, "subtitles_file_not_found", "Subtitles knows no such media file")
	ErrSubtitleNotFound    = apperr.New(apperr.KindNotFound, "subtitle_not_found", "No such subtitle")
	ErrEmbedded            = apperr.New(apperr.KindConflict, "embedded_subtitle", "An embedded track is part of the video and can't be removed")
	ErrCandidateNotFound   = apperr.New(apperr.KindNotFound, "subtitle_candidate_not_found", "OpenSubtitles no longer offers that subtitle. Search again.")
	ErrQuotaExhausted      = apperr.New(apperr.KindTooManyRequests, "subtitle_quota_exhausted", "No OpenSubtitles downloads left today")
	ErrOpenSubtitlesPaused = apperr.New(apperr.KindUnavailable, "opensubtitles_paused", AuthProblem)
	ErrOpenSubtitlesFailed = apperr.New(apperr.KindUnavailable, "opensubtitles_unavailable", "OpenSubtitles didn't answer. Try again in a minute.")
)
