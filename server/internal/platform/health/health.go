// Package health probes each external connection and publishes platform.ServiceHealthChanged when one flips.
package health

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/db"
	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

type HealthStatus string

func (HealthStatus) Values() []HealthStatus {
	return []HealthStatus{StatusUnknown, StatusHealthy, StatusUnhealthy, StatusNotConfigured}
}

const (
	StatusUnknown       HealthStatus = "UNKNOWN"
	StatusHealthy       HealthStatus = "HEALTHY"
	StatusUnhealthy     HealthStatus = "UNHEALTHY"
	StatusNotConfigured HealthStatus = "NOT_CONFIGURED"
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
var Services = []platformapi.Service{
	platformapi.ServiceTMDB,
	platformapi.ServiceQBittorrent,
	platformapi.ServiceProwlarr,
	platformapi.ServiceJellyfin,
	platformapi.ServiceOpenSubtitles,
}

// Result is what a successful probe found, for the Test toast.
type Result struct {
	Version string
	Detail  string
}

// Probe is a minimal health method on one adapter. It uses its own service's config from conns.
type Probe interface {
	Service() platformapi.Service
	Probe(ctx context.Context, conns settings.Connections) (Result, error)
}

// Probes has the probe of each service.
type Probes []Probe

// Check is the outcome of one probe. CheckedAt is zero until the service is probed in this process.
type Check struct {
	Service   platformapi.Service
	Status    HealthStatus
	Version   string
	Detail    string
	Error     string
	CheckedAt time.Time
}

// statusKey keeps each service's last status, so a flip is detected across restarts.
var statusKey = settings.NewKey(owner.Platform, "health", map[platformapi.Service]HealthStatus{})

// CheckService probes one service in the background.
type CheckService struct {
	Service platformapi.Service `json:"service"`
}

type Checker struct {
	db     *db.DB
	events *gusset.Events
	store  *settings.Store
	clock  *gusset.Clock
	probes map[platformapi.Service]Probe

	mu     sync.Mutex
	latest map[platformapi.Service]Check
}

func NewChecker(d *db.DB, events *gusset.Events, store *settings.Store, clock *gusset.Clock, probes Probes) *Checker {
	byService := make(map[platformapi.Service]Probe, len(probes))
	for _, probe := range probes {
		byService[probe.Service()] = probe
	}
	return &Checker{db: d, events: events, store: store, clock: clock, probes: byService, latest: map[platformapi.Service]Check{}}
}

func (c *Checker) RegisterHandlers(h *gusset.Handlers) {
	h.Every(CheckInterval, c.CheckAll)
	h.Job(c.checkService, gusset.HandlerOptions{Attempts: 3})
}

func (c *Checker) checkService(ctx context.Context, job CheckService) error {
	_, err := c.Check(ctx, job.Service)
	return err
}

// Check probes one service's stored config, records its status and publishes ServiceHealthChanged if it flipped.
func (c *Checker) Check(ctx context.Context, service platformapi.Service) (Check, error) {
	stored, err := settings.LoadConnections(ctx, c.store)
	if err != nil {
		return Check{}, err
	}
	check, err := c.ProbeDraft(ctx, service, stored)
	if err != nil {
		return Check{}, err
	}
	if err := c.record(ctx, check); err != nil {
		return Check{}, err
	}
	c.mu.Lock()
	c.latest[service] = check
	c.mu.Unlock()
	return check, nil
}

// ProbeDraft probes one service with the given config. It records nothing, so a draft never changes the
// stored status.
func (c *Checker) ProbeDraft(ctx context.Context, service platformapi.Service, conns settings.Connections) (Check, error) {
	probe, ok := c.probes[service]
	if !ok {
		return Check{}, fmt.Errorf("%w: %s", ErrUnknownService, service)
	}
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result, err := probe.Probe(probeCtx, conns)

	check := Check{Service: service, CheckedAt: c.clock.Now()}
	switch {
	case errors.Is(err, ErrNotConfigured):
		check.Status = StatusNotConfigured
	case err != nil:
		check.Status = StatusUnhealthy
		check.Error = err.Error()
	default:
		check.Status = StatusHealthy
		check.Version = result.Version
		check.Detail = result.Detail
	}
	return check, nil
}

// CheckAll probes every service at once.
func (c *Checker) CheckAll(ctx context.Context) error {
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
func (c *Checker) Latest(ctx context.Context) ([]Check, error) {
	stored, err := statusKey.Get(ctx, c.store)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	checks := make([]Check, 0, len(Services))
	for _, service := range Services {
		check, ok := c.latest[service]
		if !ok {
			check = Check{Service: service, Status: StatusUnknown}
			if status, found := stored[service]; found {
				check.Status = status
			}
		}
		checks = append(checks, check)
	}
	return checks, nil
}

func (c *Checker) record(ctx context.Context, check Check) error {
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
func flip(previous HealthStatus, check Check) (platformapi.ServiceHealthChanged, bool) {
	changed := platformapi.ServiceHealthChanged{Service: check.Service, Healthy: check.Status == StatusHealthy, Error: check.Error}
	switch check.Status {
	case StatusUnhealthy:
		return changed, previous != StatusUnhealthy
	case StatusHealthy:
		return changed, previous == StatusUnhealthy
	default:
		return changed, false
	}
}
