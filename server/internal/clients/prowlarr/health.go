package prowlarr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/settings"
)

const (
	pathSystemStatus   = "/api/v1/system/status"
	healthPathIndexers = "/" + pathIndexers
)

type systemStatus struct {
	Version string `json:"version"`
}

type indexer struct {
	ID int `json:"id"`
}

// HealthProbe checks the API key and lists the indexers Prowlarr has.
type HealthProbe struct {
	client *http.Client
}

var _ providers.Probe = (*HealthProbe)(nil)

func NewHealthProbe() *HealthProbe {
	return &HealthProbe{client: &http.Client{}}
}

func (p *HealthProbe) Service() domain.ExternalService { return domain.ServiceProwlarr }

func (p *HealthProbe) Probe(ctx context.Context, conns settings.Connections) (providers.Result, error) {
	conn := conns.Prowlarr
	if conn.URL == "" || conn.APIKey == "" {
		return providers.Result{}, providers.ErrNotConfigured
	}
	var status systemStatus
	if err := p.get(ctx, conn, pathSystemStatus, &status); err != nil {
		return providers.Result{}, err
	}
	var indexers []indexer
	if err := p.get(ctx, conn, healthPathIndexers, &indexers); err != nil {
		return providers.Result{}, err
	}
	return providers.Result{Version: status.Version, Detail: fmt.Sprintf("%d indexers found", len(indexers))}, nil
}

func (p *HealthProbe) get(ctx context.Context, conn settings.ProwlarrConnection, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set(apiKeyHeader, conn.APIKey)
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach Prowlarr: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("the Prowlarr API key was rejected (%s)", resp.Status)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("unexpected Prowlarr response from %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("unreadable Prowlarr response from %s: %w", path, err)
	}
	return nil
}
