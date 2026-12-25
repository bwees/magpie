package dtos

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/settings"
)

type ServiceHealthResponse struct {
	Service domain.ExternalService `json:"service"`
	Status  domain.HealthStatus    `json:"status"`
	Version string                 `json:"version"`
	Detail  string                 `json:"detail"`
	Error   string                 `json:"error"`
	// CheckedAt is absent until the service is probed after a restart.
	CheckedAt *time.Time `json:"checkedAt,omitzero"`
}

type ConnectionsResponse struct {
	TMDB          settings.TMDBConnection          `json:"tmdb"`
	QBittorrent   settings.QBittorrentConnection   `json:"qbittorrent"`
	Prowlarr      settings.ProwlarrConnection      `json:"prowlarr"`
	Jellyfin      settings.JellyfinConnection      `json:"jellyfin"`
	OpenSubtitles settings.OpenSubtitlesConnection `json:"openSubtitles"`
	Health        []ServiceHealthResponse          `json:"health"`
}

// UpdateConnectionsRequest changes only the services it names. A secret equal to the mask keeps the stored one.
type UpdateConnectionsRequest struct {
	TMDB          *settings.TMDBConnection          `json:"tmdb,omitzero"`
	QBittorrent   *settings.QBittorrentConnection   `json:"qbittorrent,omitzero"`
	Prowlarr      *settings.ProwlarrConnection      `json:"prowlarr,omitzero"`
	Jellyfin      *settings.JellyfinConnection      `json:"jellyfin,omitzero"`
	OpenSubtitles *settings.OpenSubtitlesConnection `json:"openSubtitles,omitzero"`
}

// ProbeConnectionRequest has the draft for the service in the path.
type ProbeConnectionRequest struct {
	// Service is tmdb, qbittorrent, prowlarr, jellyfin or opensubtitles.
	Service string `path:"service"`
	UpdateConnectionsRequest
}
