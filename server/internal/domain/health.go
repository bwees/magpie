package domain

import (
	"time"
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

// HealthCheck is the outcome of one probe. CheckedAt is zero until the service is probed in this process.
type HealthCheck struct {
	Service   ExternalService
	Status    HealthStatus
	Version   string
	Detail    string
	Error     string
	CheckedAt time.Time
}
