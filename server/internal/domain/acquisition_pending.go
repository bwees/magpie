package domain

import (
	"time"
)

// PendingRelease is a release held by the delay until it may be grabbed.
type PendingRelease struct {
	ID        string
	Title     TitleID
	Episodes  []EpisodeID // empty for a movie
	IndexerID int
	Release   TorznabItem
	// Trigger is what found it, AUTO or RSS; the grab reports it.
	Trigger   SearchTrigger
	Reason    RejectionReason
	PublishAt time.Time
	AddedAt   time.Time
}
