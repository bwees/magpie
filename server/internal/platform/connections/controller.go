package connections

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"magpie/internal/domain"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/health"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type ServiceHealthResponse struct {
	Service platformapi.Service `json:"service"`
	Status  health.HealthStatus `json:"status"`
	Version string              `json:"version"`
	Detail  string              `json:"detail"`
	Error   string              `json:"error"`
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

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/platform/connections", c.get, web.Route{Access: admin, ID: "getConnections", Summary: "External service connections with masked secrets and health (admin)"})
	r.Put("/platform/connections", c.save, web.Route{Access: admin, ID: "updateConnections", Summary: "Change the connections named in the body and re-check them (admin)"})
	r.Post("/platform/connections/{service}/probe", c.probe, web.Route{Access: admin, Status: http.StatusOK, ID: "probeConnection", Summary: "Probe unsaved values for one connection without saving them (admin)"})
}

func (c *Controller) probe(ctx context.Context, in ProbeConnectionRequest) (ServiceHealthResponse, error) {
	service := platformapi.Service(strings.ToUpper(in.Service))
	if !slices.Contains(health.Services, service) {
		return ServiceHealthResponse{}, ErrUnknownService.With("no connection named %s", in.Service)
	}
	check, err := c.service.Probe(ctx, service, Update(in.UpdateConnectionsRequest))
	return healthResponse(check), err
}

func (c *Controller) get(ctx context.Context, _ gusset.None) (ConnectionsResponse, error) {
	connections, err := c.service.Get(ctx)
	if err != nil {
		return ConnectionsResponse{}, err
	}
	return c.response(ctx, connections)
}

func (c *Controller) save(ctx context.Context, in UpdateConnectionsRequest) (ConnectionsResponse, error) {
	connections, err := c.service.Save(ctx, Update(in))
	if err != nil {
		return ConnectionsResponse{}, err
	}
	return c.response(ctx, connections)
}

func (c *Controller) response(ctx context.Context, connections Connections) (ConnectionsResponse, error) {
	checks, err := c.service.Health(ctx)
	if err != nil {
		return ConnectionsResponse{}, err
	}
	statuses := make([]ServiceHealthResponse, 0, len(checks))
	for _, check := range checks {
		statuses = append(statuses, healthResponse(check))
	}
	return ConnectionsResponse{
		TMDB:          connections.TMDB,
		QBittorrent:   connections.QBittorrent,
		Prowlarr:      connections.Prowlarr,
		Jellyfin:      connections.Jellyfin,
		OpenSubtitles: connections.OpenSubtitles,
		Health:        statuses,
	}, nil
}

func healthResponse(check health.Check) ServiceHealthResponse {
	response := ServiceHealthResponse{
		Service: check.Service,
		Status:  check.Status,
		Version: check.Version,
		Detail:  check.Detail,
		Error:   check.Error,
	}
	if !check.CheckedAt.IsZero() {
		checkedAt := check.CheckedAt
		response.CheckedAt = &checkedAt
	}
	return response
}
