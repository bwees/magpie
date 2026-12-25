package controllers

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type ConnectionController struct {
	service *services.ConnectionService
}

func NewConnectionController(s *services.ConnectionService) *ConnectionController {
	return &ConnectionController{service: s}
}

func (c *ConnectionController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/platform/connections", c.get, web.Route{Access: admin, ID: "getConnections", Summary: "External service connections with masked secrets and health (admin)"})
	r.Put("/platform/connections", c.save, web.Route{Access: admin, ID: "updateConnections", Summary: "Change the connections named in the body and re-check them (admin)"})
	r.Post("/platform/connections/{service}/probe", c.probe, web.Route{Access: admin, Status: http.StatusOK, ID: "probeConnection", Summary: "Probe unsaved values for one connection without saving them (admin)"})
}

func (c *ConnectionController) probe(ctx context.Context, in dtos.ProbeConnectionRequest) (dtos.ServiceHealthResponse, error) {
	service := domain.ExternalService(strings.ToUpper(in.Service))
	if !slices.Contains(providers.Services, service) {
		return dtos.ServiceHealthResponse{}, services.ErrUnknownService.With("no connection named %s", in.Service)
	}
	check, err := c.service.Probe(ctx, service, services.Update(in.UpdateConnectionsRequest))
	return healthResponse(check), err
}

func (c *ConnectionController) get(ctx context.Context, _ gusset.None) (dtos.ConnectionsResponse, error) {
	connections, err := c.service.Get(ctx)
	if err != nil {
		return dtos.ConnectionsResponse{}, err
	}
	return c.response(ctx, connections)
}

func (c *ConnectionController) save(ctx context.Context, in dtos.UpdateConnectionsRequest) (dtos.ConnectionsResponse, error) {
	connections, err := c.service.Save(ctx, services.Update(in))
	if err != nil {
		return dtos.ConnectionsResponse{}, err
	}
	return c.response(ctx, connections)
}

func (c *ConnectionController) response(ctx context.Context, connections services.Connections) (dtos.ConnectionsResponse, error) {
	checks, err := c.service.Health(ctx)
	if err != nil {
		return dtos.ConnectionsResponse{}, err
	}
	statuses := make([]dtos.ServiceHealthResponse, 0, len(checks))
	for _, check := range checks {
		statuses = append(statuses, healthResponse(check))
	}
	return dtos.ConnectionsResponse{
		TMDB:          connections.TMDB,
		QBittorrent:   connections.QBittorrent,
		Prowlarr:      connections.Prowlarr,
		Jellyfin:      connections.Jellyfin,
		OpenSubtitles: connections.OpenSubtitles,
		Health:        statuses,
	}, nil
}

func healthResponse(check domain.HealthCheck) dtos.ServiceHealthResponse {
	response := dtos.ServiceHealthResponse{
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
