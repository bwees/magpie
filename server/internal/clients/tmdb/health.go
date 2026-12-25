package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/settings"
)

const (
	defaultBaseURL     = "https://api.themoviedb.org"
	pathAuthentication = "/3/authentication"
	apiKeyParam        = "api_key"
	keyValidDetail     = "API key valid"
)

type authenticationResponse struct {
	Success       bool   `json:"success"`
	StatusMessage string `json:"status_message"`
}

// HealthProbe checks that TMDB accepts the API key.
type HealthProbe struct {
	client  *http.Client
	baseURL string
}

var _ providers.Probe = (*HealthProbe)(nil)

func NewHealthProbe() *HealthProbe {
	return &HealthProbe{client: &http.Client{}, baseURL: defaultBaseURL}
}

func (p *HealthProbe) Service() domain.ExternalService { return domain.ServiceTMDB }

func (p *HealthProbe) Probe(ctx context.Context, conns settings.Connections) (providers.Result, error) {
	conn := conns.TMDB
	if conn.APIKey == "" {
		return providers.Result{}, providers.ErrNotConfigured
	}

	query := url.Values{apiKeyParam: {conn.APIKey}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+pathAuthentication+"?"+query.Encode(), nil)
	if err != nil {
		return providers.Result{}, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return providers.Result{}, fmt.Errorf("can't reach TMDB: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body authenticationResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return providers.Result{}, fmt.Errorf("unreadable TMDB response from %s (%s): %w", pathAuthentication, resp.Status, err)
	}
	if resp.StatusCode != http.StatusOK || !body.Success {
		return providers.Result{}, fmt.Errorf("the TMDB API key was rejected: %s", body.StatusMessage)
	}
	return providers.Result{Detail: keyValidDetail}, nil
}
