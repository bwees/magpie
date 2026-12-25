package domain

import (
	"slices"
)

// WantedStatus is one wanted track's progress for a file.
type WantedStatus string

const (
	WantedStatusPending        WantedStatus = "PENDING"
	WantedStatusSearching      WantedStatus = "SEARCHING"
	WantedStatusWaitingWhisper WantedStatus = "WAITING_WHISPER"
	WantedStatusMissing        WantedStatus = "MISSING"
	WantedStatusSatisfied      WantedStatus = "SATISFIED"
)

// InProgress reports whether the track still has a search or a Whisper job ahead of it.
func (s WantedStatus) InProgress() bool {
	return s == WantedStatusPending || s == WantedStatusSearching || s == WantedStatusWaitingWhisper
}

// Coverage maps a status to what the title page shows.
func (s WantedStatus) Coverage() CoverageStatus {
	switch s {
	case WantedStatusSatisfied:
		return CoverageSatisfied
	case WantedStatusMissing:
		return CoverageMissing
	default:
		return CoveragePending
	}
}

// WantedPriority orders downloads when the daily quota is short.
type WantedPriority string

const (
	PriorityImport  WantedPriority = "IMPORT"
	PriorityManual  WantedPriority = "MANUAL"
	PriorityUpgrade WantedPriority = "UPGRADE"
	PriorityBacklog WantedPriority = "BACKLOG"
)

// priorityOrder is the quota order: new imports, then manual requests, then upgrades, then the backlog.
var priorityOrder = []WantedPriority{PriorityImport, PriorityManual, PriorityUpgrade, PriorityBacklog}

func (p WantedPriority) Rank() int { return slices.Index(priorityOrder, p) }
