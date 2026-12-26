// Package api holds the events the platform publishes to contexts.
// Spec: docs/spec/01-architecture.md#external-systems and the event catalog in docs/spec/00-context-map.md.
package api

import "magpie/internal/domain"

const TypeServiceHealthChanged = "platform.ServiceHealthChanged"

// Service names one external connection the platform health check probes.
type Service string

const (
	ServiceTMDB          Service = "TMDB"
	ServiceQBittorrent   Service = "QBITTORRENT"
	ServiceProwlarr      Service = "PROWLARR"
	ServiceJellyfin      Service = "JELLYFIN"
	ServiceOpenSubtitles Service = "OPENSUBTITLES"
)

func (Service) Values() []Service {
	return []Service{ServiceTMDB, ServiceQBittorrent, ServiceProwlarr, ServiceJellyfin, ServiceOpenSubtitles}
}

// ServiceHealthChanged is published when a connection's health check flips.
type ServiceHealthChanged struct {
	Service Service `json:"service"`
	Healthy bool    `json:"healthy"`
	Error   string  `json:"error"` // empty when healthy
}

func (ServiceHealthChanged) Type() string   { return TypeServiceHealthChanged }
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

func (MigrationProgressed) Type() string   { return TypeMigrationProgressed }
func (MigrationProgressed) Recorded() bool { return false }

// Messages lists every event this package declares.
func Messages() []domain.Message {
	return []domain.Message{ServiceHealthChanged{}, MigrationProgressed{}}
}
