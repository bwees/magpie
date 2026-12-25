package events

import (
	"magpie/internal/domain"
)

const TypeServiceHealthChanged = "platform.ServiceHealthChanged"

// ServiceHealthChanged is published when a connection's health check flips.
type ServiceHealthChanged struct {
	Service domain.ExternalService `json:"service"`
	Healthy bool                   `json:"healthy"`
	Error   string                 `json:"error"` // empty when healthy
}

func (ServiceHealthChanged) Type() string { return TypeServiceHealthChanged }

func (ServiceHealthChanged) Recorded() bool { return true }

const TypeMigrationProgressed = "platform.MigrationProgressed"

// MigrationProgressed is not in the history: the Sonarr/Radarr import's dry run or commit moved on. Phase and Step
// are the migration's own values; the wizard refetches its state when Phase changes.
type MigrationProgressed struct {
	Phase string `json:"phase"`
	Step  string `json:"step"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

func (MigrationProgressed) Type() string { return TypeMigrationProgressed }

func (MigrationProgressed) Recorded() bool { return false }

// Messages lists every event this package declares.
func Messages() []domain.Message {
	return []domain.Message{ServiceHealthChanged{}, MigrationProgressed{}}
}
