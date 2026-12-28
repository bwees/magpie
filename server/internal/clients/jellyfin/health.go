package jellyfin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/services"
	"magpie/internal/settings"
)

const (
	pathSystemInfo      = "/System/Info"
	authorizationHeader = "Authorization"
	// Jellyfin 12 accepts the API key only in this header; X-Emby-Token and api_key are disabled.
	tokenAuthorization = `MediaBrowser Token="%s"`
)

var minServerVersion = []int{12}

type systemInfo struct {
	Version    string `json:"Version"`
	ServerName string `json:"ServerName"`
	ID         string `json:"Id"`
}

// HealthProbe checks the API key and that the server runs Jellyfin 12 or newer.
type HealthProbe struct {
	client *http.Client
}

var _ providers.Probe = (*HealthProbe)(nil)

func NewHealthProbe() *HealthProbe {
	return &HealthProbe{client: &http.Client{}}
}

func (p *HealthProbe) Service() domain.ExternalService { return domain.ServiceJellyfin }

func (p *HealthProbe) Probe(ctx context.Context, conns settings.Connections) (providers.Result, error) {
	conn := conns.Jellyfin
	if conn.URL == "" || conn.APIKey == "" {
		return providers.Result{}, providers.ErrNotConfigured
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.URL+pathSystemInfo, nil)
	if err != nil {
		return providers.Result{}, err
	}
	req.Header.Set(authorizationHeader, fmt.Sprintf(tokenAuthorization, conn.APIKey))
	resp, err := p.client.Do(req)
	if err != nil {
		return providers.Result{}, fmt.Errorf("can't reach Jellyfin: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return providers.Result{}, fmt.Errorf("the Jellyfin API key was rejected (%s)", resp.Status)
	case resp.StatusCode != http.StatusOK:
		return providers.Result{}, fmt.Errorf("unexpected Jellyfin response from %s: %s", pathSystemInfo, resp.Status)
	}
	var info systemInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return providers.Result{}, fmt.Errorf("unreadable Jellyfin response from %s: %w", pathSystemInfo, err)
	}

	recent, err := services.VersionAtLeast(info.Version, minServerVersion...)
	if err != nil {
		return providers.Result{}, err
	}
	if !recent {
		return providers.Result{}, fmt.Errorf("this server runs Jellyfin %s; Magpie needs Jellyfin 12 or newer", info.Version)
	}
	return providers.Result{Version: info.Version, Detail: info.ServerName}, nil
}
