package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

// SecretMask stands in for a stored secret in responses. Sending it back keeps the stored value.
const SecretMask = "••••••••"

const urlPathSeparator = "/"

var (
	ErrInvalidConnection = apperr.New(apperr.KindInvalid, "invalid_connection", "the connection settings are not valid")
	ErrUnknownService    = apperr.New(apperr.KindNotFound, "unknown_service", "no connection has that name")
	categoryPattern      = regexp.MustCompile(`^[a-z0-9-]+$`)
	urlSchemes           = map[string]bool{"http": true, "https": true}
)

// Connections is every service's config.
type Connections = settings.Connections

// Update changes only the services that are set.
type Update struct {
	TMDB          *settings.TMDBConnection
	QBittorrent   *settings.QBittorrentConnection
	Prowlarr      *settings.ProwlarrConnection
	Jellyfin      *settings.JellyfinConnection
	OpenSubtitles *settings.OpenSubtitlesConnection
}

type ConnectionService struct {
	*Base
	checker *providers.HealthChecker
}

func NewConnectionService(base *Base, checker *providers.HealthChecker) *ConnectionService {
	return &ConnectionService{Base: base, checker: checker}
}

// Get returns the stored config with secrets masked.
func (s *ConnectionService) Get(ctx context.Context) (Connections, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return Connections{}, err
	}
	return masked(stored), nil
}

// Save validates and stores the changed services, then queues a health check for each in the same transaction.
func (s *ConnectionService) Save(ctx context.Context, update Update) (Connections, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return Connections{}, err
	}
	next, changed, err := merge(stored, update)
	if err != nil {
		return Connections{}, err
	}

	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := errors.Join(
			settings.TMDB.Set(ctx, s.settings, next.TMDB),
			settings.QBittorrent.Set(ctx, s.settings, next.QBittorrent),
			settings.Prowlarr.Set(ctx, s.settings, next.Prowlarr),
			settings.Jellyfin.Set(ctx, s.settings, next.Jellyfin),
			settings.OpenSubtitles.Set(ctx, s.settings, next.OpenSubtitles),
		); err != nil {
			return err
		}
		for _, service := range changed {
			if err := s.jobs.Enqueue(ctx, providers.CheckService{Service: service}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Connections{}, err
	}
	return masked(next), nil
}

// Probe checks the draft values for one service against the live service. It saves nothing and does not
// change the stored health status. A masked secret in the draft uses the stored secret.
func (s *ConnectionService) Probe(ctx context.Context, service domain.ExternalService, draft Update) (domain.HealthCheck, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return domain.HealthCheck{}, err
	}
	next, changed, err := merge(stored, draft)
	if err != nil {
		return domain.HealthCheck{}, err
	}
	if !slices.Contains(changed, service) {
		return domain.HealthCheck{}, ErrInvalidConnection.With("the request has no values for %s", service)
	}
	return s.checker.ProbeDraft(ctx, service, next)
}

// merge applies the update to the stored config and lists the services it changed.
func merge(stored Connections, update Update) (Connections, []domain.ExternalService, error) {
	var err error
	next := stored
	var changed []domain.ExternalService

	if update.TMDB != nil {
		next.TMDB = settings.TMDBConnection{APIKey: keepSecret(update.TMDB.APIKey, stored.TMDB.APIKey)}
		changed = append(changed, domain.ServiceTMDB)
	}
	if update.QBittorrent != nil {
		qb := *update.QBittorrent
		qb.APIKey = keepSecret(qb.APIKey, stored.QBittorrent.APIKey)
		if qb.Category == "" {
			qb.Category = settings.DefaultQBittorrentCategory
		}
		if !categoryPattern.MatchString(qb.Category) {
			return Connections{}, nil, ErrInvalidConnection.With("qBittorrent category may use only a-z, 0-9 and -")
		}
		qb.RemotePath, qb.LocalPath = strings.TrimSpace(qb.RemotePath), strings.TrimSpace(qb.LocalPath)
		if (qb.RemotePath == "") != (qb.LocalPath == "") {
			return Connections{}, nil, ErrInvalidConnection.With("set both qBittorrent paths, or neither")
		}
		if qb.URL, err = normaliseURL(qb.URL); err != nil {
			return Connections{}, nil, ErrInvalidConnection.With("qBittorrent %s", err)
		}
		next.QBittorrent = qb
		changed = append(changed, domain.ServiceQBittorrent)
	}
	if update.Prowlarr != nil {
		prowlarr := settings.ProwlarrConnection{APIKey: keepSecret(update.Prowlarr.APIKey, stored.Prowlarr.APIKey)}
		if prowlarr.URL, err = normaliseURL(update.Prowlarr.URL); err != nil {
			return Connections{}, nil, ErrInvalidConnection.With("Prowlarr %s", err)
		}
		next.Prowlarr = prowlarr
		changed = append(changed, domain.ServiceProwlarr)
	}
	if update.Jellyfin != nil {
		jellyfin := settings.JellyfinConnection{APIKey: keepSecret(update.Jellyfin.APIKey, stored.Jellyfin.APIKey)}
		if jellyfin.URL, err = normaliseURL(update.Jellyfin.URL); err != nil {
			return Connections{}, nil, ErrInvalidConnection.With("Jellyfin %s", err)
		}
		next.Jellyfin = jellyfin
		changed = append(changed, domain.ServiceJellyfin)
	}
	if update.OpenSubtitles != nil {
		next.OpenSubtitles = settings.OpenSubtitlesConnection{
			Username: strings.TrimSpace(update.OpenSubtitles.Username),
			Password: keepSecret(update.OpenSubtitles.Password, stored.OpenSubtitles.Password),
		}
		changed = append(changed, domain.ServiceOpenSubtitles)
	}
	return next, changed, nil
}

func (s *ConnectionService) Health(ctx context.Context) ([]domain.HealthCheck, error) {
	return s.checker.Latest(ctx)
}

func (s *ConnectionService) stored(ctx context.Context) (Connections, error) {
	return settings.LoadConnections(ctx, s.settings)
}

func masked(c Connections) Connections {
	c.TMDB.APIKey = connectionMask(c.TMDB.APIKey)
	c.QBittorrent.APIKey = connectionMask(c.QBittorrent.APIKey)
	c.Prowlarr.APIKey = connectionMask(c.Prowlarr.APIKey)
	c.Jellyfin.APIKey = connectionMask(c.Jellyfin.APIKey)
	c.OpenSubtitles.Password = connectionMask(c.OpenSubtitles.Password)
	return c
}

func connectionMask(secret string) string {
	if secret == "" {
		return ""
	}
	return SecretMask
}

func keepSecret(incoming, stored string) string {
	if incoming == SecretMask {
		return stored
	}
	return strings.TrimSpace(incoming)
}

// normaliseURL accepts an empty URL (not configured) or an absolute http(s) URL, without a trailing slash.
func normaliseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !urlSchemes[u.Scheme] {
		return "", fmt.Errorf("address %q must be an absolute http or https URL", raw)
	}
	return strings.TrimRight(raw, urlPathSeparator), nil
}
