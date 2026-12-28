package dtos

import (
	"time"

	"magpie/internal/domain"
)

// The Seerr types use Seerr's own names and numbers: server/lib/permissions.ts and server/constants in
// https://github.com/seerr-team/seerr.

type SeerrPermission int

const (
	SeerrAdmin             SeerrPermission = 2
	SeerrMayRequest        SeerrPermission = 32
	SeerrAutoApproveMovies SeerrPermission = 256
	SeerrAutoApproveTV     SeerrPermission = 512
	SeerrViewRequests      SeerrPermission = 16384
)

type SeerrRequestStatus int

const (
	SeerrRequestPending SeerrRequestStatus = iota + 1
	SeerrRequestApproved
	SeerrRequestDeclined
	SeerrRequestFailed
	SeerrRequestCompleted
)

type SeerrMediaStatus int

const (
	SeerrMediaUnknown SeerrMediaStatus = iota + 1
	SeerrMediaPending
	SeerrMediaProcessing
	SeerrMediaPartiallyAvailable
	SeerrMediaAvailable
)

type SeerrMediaType string

const (
	SeerrMovie SeerrMediaType = "movie"
	SeerrTV    SeerrMediaType = "tv"
)

// SeerrMediaServerJellyfin says that users sign in with Jellyfin.
const SeerrMediaServerJellyfin = 2

type SeerrPublicSettings struct {
	Initialized      bool   `json:"initialized"`
	ApplicationTitle string `json:"applicationTitle"`
	MediaServerType  int    `json:"mediaServerType"`
	MediaServerLogin bool   `json:"mediaServerLogin"`
	LocalLogin       bool   `json:"localLogin"`
	// NewPlexLogin says that new Jellyfin users can sign in. Seerr did not change its name.
	NewPlexLogin           bool `json:"newPlexLogin"`
	Movie4KEnabled         bool `json:"movie4kEnabled"`
	Series4KEnabled        bool `json:"series4kEnabled"`
	PartialRequestsEnabled bool `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool `json:"enableSpecialEpisodes"`
}

type SeerrSliderType int

const (
	SeerrTrending       SeerrSliderType = 4
	SeerrPopularMovies  SeerrSliderType = 5
	SeerrUpcomingMovies SeerrSliderType = 7
	SeerrPopularTV      SeerrSliderType = 9
	SeerrUpcomingTV     SeerrSliderType = 11
)

type SeerrSlider struct {
	ID        int             `json:"id"`
	Type      SeerrSliderType `json:"type"`
	Order     int             `json:"order"`
	IsBuiltIn bool            `json:"isBuiltIn"`
	Enabled   bool            `json:"enabled"`
	Title     *string         `json:"title"`
	Data      *string         `json:"data"`
}

type SeerrUser struct {
	ID             int64           `json:"id"`
	DisplayName    string          `json:"displayName"`
	JellyfinUserID *string         `json:"jellyfinUserId,omitzero"`
	Permissions    SeerrPermission `json:"permissions"`
}

type SeerrJellyfinSettings struct {
	ServerID string `json:"serverId"`
}

type SeerrImportRequest struct {
	JellyfinUserIDs []string `json:"jellyfinUserIds"`
}

type SeerrRequester struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
}

type SeerrSeasonRequest struct {
	SeasonNumber int                `json:"seasonNumber"`
	Status       SeerrRequestStatus `json:"status"`
}

type SeerrRequest struct {
	ID          int64                `json:"id"`
	Type        SeerrMediaType       `json:"type"`
	Status      SeerrRequestStatus   `json:"status"`
	Is4K        bool                 `json:"is4k"`
	RequestedBy SeerrRequester       `json:"requestedBy"`
	Seasons     []SeerrSeasonRequest `json:"seasons"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	Media       *SeerrMediaInfo      `json:"media,omitzero"`
}

type SeerrSeason struct {
	SeasonNumber int              `json:"seasonNumber"`
	Status       SeerrMediaStatus `json:"status"`
	Status4K     SeerrMediaStatus `json:"status4k"`
}

// SeerrDownloadStatus has the words of Sonarr and Radarr, which Seerr passes on.
type SeerrDownloadStatus string

const (
	SeerrDownloadQueued    SeerrDownloadStatus = "queued"
	SeerrDownloadLoading   SeerrDownloadStatus = "downloading"
	SeerrDownloadPaused    SeerrDownloadStatus = "paused"
	SeerrDownloadWarning   SeerrDownloadStatus = "warning"
	SeerrDownloadCompleted SeerrDownloadStatus = "completed"
)

type SeerrEpisode struct {
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
}

// SeerrDownload is there one time for each episode in the download, each time with the full size.
type SeerrDownload struct {
	DownloadID domain.DownloadID   `json:"downloadId"`
	MediaType  SeerrMediaType      `json:"mediaType"`
	Status     SeerrDownloadStatus `json:"status"`
	Size       int64               `json:"size"`
	SizeLeft   int64               `json:"sizeLeft"`
	// TimeLeft is a .NET TimeSpan, such as 0.00:12:00.
	TimeLeft string        `json:"timeLeft,omitzero"`
	Episode  *SeerrEpisode `json:"episode,omitzero"`
}

type SeerrMediaInfo struct {
	ID             domain.TmdbID    `json:"id"`
	TmdbID         domain.TmdbID    `json:"tmdbId"`
	MediaType      SeerrMediaType   `json:"mediaType"`
	Status         SeerrMediaStatus `json:"status"`
	Status4K       SeerrMediaStatus `json:"status4k"`
	DownloadStatus []SeerrDownload  `json:"downloadStatus"`
	Seasons        []SeerrSeason    `json:"seasons"`
	Requests       []SeerrRequest   `json:"requests,omitzero"`
}

type SeerrPageInfo struct {
	Page     int `json:"page"`
	Pages    int `json:"pages"`
	PageSize int `json:"pageSize"`
	Results  int `json:"results"`
}

type SeerrRequestPage struct {
	PageInfo SeerrPageInfo  `json:"pageInfo"`
	Results  []SeerrRequest `json:"results"`
}

type SeerrRequestCount struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Approved  int `json:"approved"`
	Declined  int `json:"declined"`
	Completed int `json:"completed"`
}

type SeerrQuota struct {
	Limit      int  `json:"limit"`
	Used       int  `json:"used"`
	Restricted bool `json:"restricted"`
}

type SeerrUserQuota struct {
	Movie SeerrQuota `json:"movie"`
	TV    SeerrQuota `json:"tv"`
}

type SeerrSignInRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type SeerrQuickConnectCode struct {
	Code   string `json:"code"`
	Secret string `json:"secret"`
}

type SeerrQuickConnectRequest struct {
	Secret string `json:"secret"`
}

type SeerrNewRequest struct {
	MediaType SeerrMediaType `json:"mediaType"`
	MediaID   domain.TmdbID  `json:"mediaId"`
	Seasons   []int          `json:"seasons"`
}

// SeerrError is the body of a refused request. Clients tell some refusals apart by the field that has the text.
type SeerrError struct {
	Status  int    `json:"status"`
	Message string `json:"message,omitzero"`
	Reason  string `json:"error,omitzero"`
}

func (e SeerrError) Error() string { return "seerr: " + e.Message + e.Reason }
