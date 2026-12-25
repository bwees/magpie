package fakes

import (
	"context"
	"sync"

	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/health"
)

// ConnectionChecker returns a set status for each service. A service with no set status is not configured.
type ConnectionChecker struct {
	mu     sync.Mutex
	checks map[platformapi.Service]health.Check
}

func NewConnectionChecker() *ConnectionChecker {
	return &ConnectionChecker{checks: map[platformapi.Service]health.Check{}}
}

// Set makes the next checks of service return status and the error text.
func (c *ConnectionChecker) Set(service platformapi.Service, status health.HealthStatus, errText string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checks[service] = health.Check{Service: service, Status: status, Error: errText}
}

func (c *ConnectionChecker) Check(_ context.Context, service platformapi.Service) (health.Check, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	check, ok := c.checks[service]
	if !ok {
		return health.Check{Service: service, Status: health.StatusNotConfigured}, nil
	}
	return check, nil
}
