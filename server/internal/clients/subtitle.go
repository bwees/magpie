package clients

import (
	"context"
	"errors"
	"fmt"
	"time"

	"magpie/internal/domain"
)

// OpenSubtitles is implemented by internal/clients/opensubtitles. The app API key is built in;
// the adapter reads the user's login from platform connection config and keeps the token.
type OpenSubtitles interface {
	// Login exchanges the configured login for a fresh token, which later calls use. ErrAuth on bad or
	// missing credentials.
	Login(ctx context.Context) (Token, error)
	// Search queries by moviehash plus tmdb/imdb id, season, episode and language. Max 5 req/s.
	Search(ctx context.Context, q SubtitleQuery) ([]domain.SubtitleCandidate, error)
	// Download returns the subtitle content and the remaining daily quota. ErrAuth without a valid token;
	// ErrQuotaExceeded when no downloads are left before resetAt.
	Download(ctx context.Context, fileID int64) (content []byte, remaining int, resetAt time.Time, err error)
}

type Token struct {
	Value     string
	ExpiresAt time.Time
	VIP       bool
	// AllowedDownloads is the account's daily download quota.
	AllowedDownloads int
}

// SubtitleQuery is comparable so fakes can key results by it. Season and Episode are 0 for movies; for an
// episode, Tmdb and Imdb identify the series.
type SubtitleQuery struct {
	MovieHash string
	Tmdb      domain.TmdbID
	Imdb      string // "" when unknown
	Season    int
	Episode   int
	Language  domain.Language
}

// SidecarFiles writes and removes subtitle files next to videos. Implemented by internal/clients/disk.
type SidecarFiles interface {
	// Write replaces the file at path with content.
	Write(path string, content []byte) error
	// Remove deletes path. A missing file is not an error.
	Remove(path string) error
	// Move renames from to to, replacing to. A missing from returns an error matching fs.ErrNotExist.
	Move(from, to string) error
}

var (
	// ErrAuth: re-login once, then pause and notify.
	ErrAuth = errors.New("opensubtitles: authentication failed")
	// ErrQuotaExceeded: pause downloads until the quota resets.
	ErrQuotaExceeded = errors.New("opensubtitles: daily download quota exceeded")
	// ErrRateLimited: back off with Retry-After. The adapter returns it as a *RetryAfterError.
	ErrRateLimited = errors.New("opensubtitles: rate limited")
	// ErrOpenSubtitlesUnavailable: retry with backoff.
	ErrOpenSubtitlesUnavailable = errors.New("opensubtitles: unavailable")
)

// RetryAfterError is ErrRateLimited with the wait OpenSubtitles asked for.
type RetryAfterError struct {
	Wait time.Duration
}

func (e *RetryAfterError) Error() string {
	return fmt.Sprintf("%s: retry after %s", ErrRateLimited, e.Wait)
}

func (e *RetryAfterError) Is(target error) bool { return target == ErrRateLimited }

// Syncer is implemented by internal/clients/subsync.
type Syncer interface {
	// Sync aligns subtitle timing to the video's speech (Go port of ffsubsync: VAD + offset search).
	// audioStream is the stream index of the track to listen to.
	// Returns the shifted subtitle and the applied offset; ErrNoSpeech if alignment is not confident.
	Sync(ctx context.Context, videoPath string, audioStream int, srt []byte) (synced []byte, offset time.Duration, err error)
}

// ErrNoSpeech means the video has no usable speech or the subtitle doesn't line up with it
// confidently. The caller keeps the subtitle unsynced.
var ErrNoSpeech = errors.New("subtitles: no confident alignment between speech and subtitle")
