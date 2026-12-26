package clients

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

// Prowlarr is implemented by internal/clients/prowlarr.
// Errors: ErrUnauthorized, *ErrIndexerFailed (Torznab <error>), ErrTimeout, ErrUnavailable.
type Prowlarr interface {
	// Indexers lists enabled torrent indexers with Torznab caps and Prowlarr's view of their health.
	// Called hourly and on demand. One indexer failing its caps call doesn't fail the list.
	Indexers(ctx context.Context) ([]domain.ProwlarrIndexer, error)
	// WebURL is Prowlarr's own UI, where indexers are configured. "" when no connection is set up.
	WebURL(ctx context.Context) (string, error)
	// Search queries ONE indexer's Torznab endpoint (/{id}/api). Never the aggregate search.
	// The query carries ID params the indexer supports, else a title query. ctx lives as long as the
	// search: the caller reports FAILED after the search timeout but still takes a later answer.
	Search(ctx context.Context, indexerID int, q TorznabQuery) ([]domain.TorznabItem, error)
	// RSS fetches an indexer's recent feed (Torznab search with no query).
	RSS(ctx context.Context, indexerID int, categories []int) ([]domain.TorznabItem, error)
	// Download fetches a .torrent; returns MagnetRedirect when the URL 30x-redirects to a magnet.
	Download(ctx context.Context, link string) (TorrentPayload, error)
}

// TorznabQuery is one search. Kind picks movie-search or tv-search; empty fields are left out.
type TorznabQuery struct {
	Kind       domain.MediaKind
	Query      string
	Imdb       string
	Tmdb       domain.TmdbID
	Tvdb       string
	Season     *int
	Episode    *int
	Year       *int
	Categories []int
}

// TorrentPayload is a downloaded .torrent, or the magnet its link redirected to.
type TorrentPayload struct {
	Torrent        []byte // bencoded .torrent; nil when MagnetRedirect is set
	MagnetRedirect string
}

// QBittorrent is implemented by internal/clients/qbittorrent. Requires qBittorrent ≥ 5.2 (WebAPI ≥ 2.15).
// Auth: API key (Authorization: Bearer). Errors: ErrUnauthorized, ErrTorrentNotFound (hash gone), ErrUnavailable.
type QBittorrent interface {
	// Version is the startup check; below MinWebAPIVersion it returns the version and ErrUnsupportedVersion.
	Version(ctx context.Context) (WebAPIVersion, error)
	// AddTorrent adds a parsed .torrent or magnet in the configured category, started, whatever qBittorrent's
	// own defaults say. Magnets stop at StopMetadataReceived for their file check. Returns the info hash.
	AddTorrent(ctx context.Context, t TorrentRequest) (InfoHash string, err error)
	Start(ctx context.Context, hashes ...string) error
	Delete(ctx context.Context, deleteFiles bool, hashes ...string) error
	// Files returns the file list; empty until has_metadata.
	Files(ctx context.Context, hash string) ([]TorrentFile, error)
	// Sync returns incremental state since rid (sync/maindata), merged by the adapter into the full
	// state of Magpie's category. Pass 0 for a full update, then the returned RID.
	Sync(ctx context.Context, rid int64) (SyncState, error)
	// SetShareLimits always sends the full parameter set (ratio, seeding time, inactive time, action, mode).
	SetShareLimits(ctx context.Context, hash string, l ShareLimits) error
	// FreeSpace is the free bytes on qBittorrent's download disk (sync/maindata server_state.free_space_on_disk).
	FreeSpace(ctx context.Context) (int64, error)
}

// DownloadFiles is implemented by internal/clients/disk.
type DownloadFiles interface {
	// RemoveAll deletes a file, or a folder with everything in it. A path already gone is not an error.
	RemoveAll(path string) error
}

type WebAPIVersion struct{ Major, Minor, Patch int }

// MinWebAPIVersion is qBittorrent 5.2's WebAPI version.
var MinWebAPIVersion = WebAPIVersion{Major: 2, Minor: 15}

type StopCondition string

const (
	StopNone             StopCondition = "NONE"
	StopMetadataReceived StopCondition = "METADATA_RECEIVED"
)

// TorrentRequest carries either Torrent or Magnet.
type TorrentRequest struct {
	Torrent       []byte
	Magnet        string
	Category      string
	SavePath      string // "" = qBittorrent's default for the category
	StopCondition StopCondition
}

type TorrentFile struct {
	Index    int
	Path     string // relative to the torrent's content root
	Size     int64
	Progress float64
	Priority int // 0 = not downloaded
}

type Torrent struct {
	Hash         string
	Name         string
	Category     string
	Status       domain.TorrentStatus
	HasMetadata  bool
	Progress     float64 // 0..1
	SizeBytes    int64
	DownloadBps  int64
	UploadBps    int64
	ETA          time.Duration
	Ratio        float64
	SeedingTime  time.Duration
	ContentPath  string // as qBittorrent reports it; Library applies the remote path mapping
	AddedAt      time.Time
	CompletedAt  *time.Time
	LastActivity time.Time
}

// SyncState is the merged view after one sync/maindata call.
type SyncState struct {
	RID      int64
	Torrents map[string]Torrent // by hash
}

type ShareLimitAction string

const (
	ShareStop              ShareLimitAction = "STOP"
	ShareRemove            ShareLimitAction = "REMOVE"
	ShareRemoveWithContent ShareLimitAction = "REMOVE_WITH_CONTENT"
	ShareSuperSeeding      ShareLimitAction = "ENABLE_SUPER_SEEDING"
)

type ShareLimitMode string

const (
	ShareLimitsGlobal    ShareLimitMode = "GLOBAL"
	ShareLimitsUnlimited ShareLimitMode = "UNLIMITED"
	ShareLimitsCustom    ShareLimitMode = "CUSTOM"
)

type ShareLimits struct {
	Ratio               float64
	SeedingTime         time.Duration
	InactiveSeedingTime time.Duration
	Action              ShareLimitAction
	Mode                ShareLimitMode
}

// TrashGuides is implemented by internal/clients/trash. It reads TRaSH Guides' public JSON
// (docs/json/{radarr,sonarr}). Errors: ErrUnavailable.
type TrashGuides interface {
	CustomFormats(ctx context.Context, app domain.TrashApp) ([]TrashCustomFormat, error)
	QualityProfiles(ctx context.Context, app domain.TrashApp) ([]domain.TrashQualityProfile, error)
	QualitySizes(ctx context.Context, app domain.TrashApp) ([]TrashQualitySize, error)
}

type TrashCustomFormat struct {
	TrashID             string
	Name                string
	Scores              map[string]int // trash_scores: score per profile context, e.g. "default"
	IncludeWhenRenaming bool
	Specs               []domain.FormatSpec
}

// TrashQualitySize is TRaSH's recommended MB per minute for one quality.
type TrashQualitySize struct {
	Quality string
	Sizes   domain.SizeLimits
}

var (
	ErrUnauthorized               = errors.New("acquisition: unauthorized")
	ErrTimeout                    = errors.New("acquisition: request timed out")
	ErrDownloadServiceUnavailable = errors.New("acquisition: service unavailable")
	// ErrUnsupportedVersion is WebAPI older than 2.15.
	ErrUnsupportedVersion = apperr.New(apperr.KindUnavailable, "qbittorrent_unsupported", "Magpie needs qBittorrent 5.2 or newer")
	ErrTorrentNotFound    = errors.New("qbittorrent: torrent not found")
)

// ErrIndexerFailed is a Torznab <error> answer from one indexer.
type ErrIndexerFailed struct {
	Code    int
	Message string
}

func (e *ErrIndexerFailed) Error() string {
	return fmt.Sprintf("indexer error %d: %s", e.Code, e.Message)
}

// CacheKey identifies a query in the per-indexer result cache.
func (q TorznabQuery) CacheKey() string {
	number := func(n *int) string {
		if n == nil {
			return ""
		}
		return strconv.Itoa(*n)
	}
	return strings.Join([]string{
		string(q.Kind), q.Query, q.Imdb, strconv.FormatInt(int64(q.Tmdb), 10), q.Tvdb,
		number(q.Season), number(q.Episode), number(q.Year), fmt.Sprint(q.Categories),
	}, "|")
}
