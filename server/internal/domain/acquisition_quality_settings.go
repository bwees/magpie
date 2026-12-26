package domain

import (
	"time"
)

const (
	DefaultSettleWindow = 30 * time.Second
	MinSettleWindow     = 5 * time.Second
	MaxSettleWindow     = 120 * time.Second
	MinDefaultDelay     = 0
	MaxDefaultDelay     = 24 * time.Hour
)

// TrashSyncState records the last TRaSH sync attempt.
type TrashSyncState struct {
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitempty"`
	LastSyncedAt  *time.Time `json:"lastSyncedAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
}
