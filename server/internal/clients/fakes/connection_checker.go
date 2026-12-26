package fakes

import (
	"context"
	"sync"

	"magpie/internal/domain"
)

// ConnectionChecker returns a set status for each service. A service with no set status is not configured.
type ConnectionChecker struct {
	mu     sync.Mutex
	checks map[domain.ExternalService]domain.HealthCheck
}

func NewConnectionChecker() *ConnectionChecker {
	return &ConnectionChecker{checks: map[domain.ExternalService]domain.HealthCheck{}}
}

// Set makes the next checks of service return status and the error text.
func (c *ConnectionChecker) Set(service domain.ExternalService, status domain.HealthStatus, errText string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checks[service] = domain.HealthCheck{Service: service, Status: status, Error: errText}
}

func (c *ConnectionChecker) Check(_ context.Context, service domain.ExternalService) (domain.HealthCheck, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	check, ok := c.checks[service]
	if !ok {
		return domain.HealthCheck{Service: service, Status: domain.StatusNotConfigured}, nil
	}
	return check, nil
}
