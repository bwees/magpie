package providers

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

const (
	CheckInterval = time.Minute
	probeTimeout  = 10 * time.Second
)

var (
	// ErrNotConfigured is what a probe returns when its connection has no URL or credentials yet.
	ErrNotConfigured  = errors.New("health: connection is not configured")
	ErrUnknownService = errors.New("health: no probe for that service")
)

// Services lists every connection in the order the UI shows them.
var Services = []domain.ExternalService{
	domain.ServiceTMDB,
	domain.ServiceQBittorrent,
	domain.ServiceProwlarr,
	domain.ServiceJellyfin,
	domain.ServiceOpenSubtitles,
}

// Result is what a successful probe found, for the Test toast.
type Result struct {
	Version string
	Detail  string
}

// Probe is a minimal health method on one adapter. It uses its own service's config from conns.
type Probe interface {
	Service() domain.ExternalService
	Probe(ctx context.Context, conns settings.Connections) (Result, error)
}

// Probes has the probe of each service.
type Probes []Probe

// statusKey keeps each service's last status, so a flip is detected across restarts.
var statusKey = settings.NewKey(owner.Platform, "health", map[domain.ExternalService]domain.HealthStatus{})

// CheckService probes one service in the background.
type CheckService struct {
	Service domain.ExternalService `json:"service"`
}

type HealthChecker struct {
	db     *database.DB
	events *gusset.Events
	store  *settings.Store
	clock  *gusset.Clock
	probes map[domain.ExternalService]Probe

	mu     sync.Mutex
	latest map[domain.ExternalService]domain.HealthCheck
}

func NewHealthChecker(d *database.DB, events *gusset.Events, store *settings.Store, clock *gusset.Clock, probes Probes) *HealthChecker {
	byService := make(map[domain.ExternalService]Probe, len(probes))
	for _, probe := range probes {
		byService[probe.Service()] = probe
	}
	return &HealthChecker{db: d, events: events, store: store, clock: clock, probes: byService, latest: map[domain.ExternalService]domain.HealthCheck{}}
}

func (c *HealthChecker) RegisterHandlers(h *gusset.Handlers) {
	h.Every(CheckInterval, c.CheckAll)
	h.Job(c.checkService, gusset.HandlerOptions{Attempts: 3})
}

func (c *HealthChecker) checkService(ctx context.Context, job CheckService) error {
	_, err := c.Check(ctx, job.Service)
	return err
}

// Check probes one service's stored config, records its status and publishes ServiceHealthChanged if it flipped.
func (c *HealthChecker) Check(ctx context.Context, service domain.ExternalService) (domain.HealthCheck, error) {
	stored, err := settings.LoadConnections(ctx, c.store)
	if err != nil {
		return domain.HealthCheck{}, err
	}
	check, err := c.ProbeDraft(ctx, service, stored)
	if err != nil {
		return domain.HealthCheck{}, err
	}
	if err := c.record(ctx, check); err != nil {
		return domain.HealthCheck{}, err
	}
	c.mu.Lock()
	c.latest[service] = check
	c.mu.Unlock()
	return check, nil
}

// ProbeDraft probes one service with the given config. It records nothing, so a draft never changes the
// stored status.
func (c *HealthChecker) ProbeDraft(ctx context.Context, service domain.ExternalService, conns settings.Connections) (domain.HealthCheck, error) {
	probe, ok := c.probes[service]
	if !ok {
		return domain.HealthCheck{}, fmt.Errorf("%w: %s", ErrUnknownService, service)
	}
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result, err := probe.Probe(probeCtx, conns)

	check := domain.HealthCheck{Service: service, CheckedAt: c.clock.Now()}
	switch {
	case errors.Is(err, ErrNotConfigured):
		check.Status = domain.StatusNotConfigured
	case err != nil:
		check.Status = domain.StatusUnhealthy
		check.Error = err.Error()
	default:
		check.Status = domain.StatusHealthy
		check.Version = result.Version
		check.Detail = result.Detail
	}
	return check, nil
}

// CheckAll probes every service at once.
func (c *HealthChecker) CheckAll(ctx context.Context) error {
	var wg sync.WaitGroup
	errs := make([]error, len(Services))
	for i, service := range Services {
		if _, ok := c.probes[service]; !ok {
			continue
		}
		wg.Go(func() {
			_, errs[i] = c.Check(ctx, service)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Latest returns every service's most recent check, falling back to its stored status before the first probe.
func (c *HealthChecker) Latest(ctx context.Context) ([]domain.HealthCheck, error) {
	stored, err := statusKey.Get(ctx, c.store)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	checks := make([]domain.HealthCheck, 0, len(Services))
	for _, service := range Services {
		check, ok := c.latest[service]
		if !ok {
			check = domain.HealthCheck{Service: service, Status: domain.StatusUnknown}
			if status, found := stored[service]; found {
				check.Status = status
			}
		}
		checks = append(checks, check)
	}
	return checks, nil
}

func (c *HealthChecker) record(ctx context.Context, check domain.HealthCheck) error {
	stored, err := statusKey.Get(ctx, c.store)
	if err != nil {
		return err
	}
	if stored[check.Service] == check.Status {
		return nil
	}
	return c.db.Write(ctx, func(ctx context.Context) error {
		stored, err := statusKey.Get(ctx, c.store)
		if err != nil {
			return err
		}
		previous := stored[check.Service]
		if previous == check.Status {
			return nil
		}
		next := maps.Clone(stored)
		next[check.Service] = check.Status
		if err := statusKey.Set(ctx, c.store, next); err != nil {
			return err
		}
		if changed, flipped := flip(previous, check); flipped {
			return c.events.Publish(ctx, changed)
		}
		return nil
	})
}

// flip treats a service as healthy until a probe says otherwise: the first failure publishes, the first
// success after a failure publishes, and an unconfigured service never does.
func flip(previous domain.HealthStatus, check domain.HealthCheck) (events.ServiceHealthChanged, bool) {
	changed := events.ServiceHealthChanged{Service: check.Service, Healthy: check.Status == domain.StatusHealthy, Error: check.Error}
	switch check.Status {
	case domain.StatusUnhealthy:
		return changed, previous != domain.StatusUnhealthy
	case domain.StatusHealthy:
		return changed, previous == domain.StatusUnhealthy
	default:
		return changed, false
	}
}
