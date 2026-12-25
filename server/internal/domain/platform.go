package domain

// ExternalService names one external connection the platform health check probes.
type ExternalService string

const (
	ServiceTMDB          ExternalService = "TMDB"
	ServiceQBittorrent   ExternalService = "QBITTORRENT"
	ServiceProwlarr      ExternalService = "PROWLARR"
	ServiceJellyfin      ExternalService = "JELLYFIN"
	ServiceOpenSubtitles ExternalService = "OPENSUBTITLES"
)

func (ExternalService) Values() []ExternalService {
	return []ExternalService{ServiceTMDB, ServiceQBittorrent, ServiceProwlarr, ServiceJellyfin, ServiceOpenSubtitles}
}
