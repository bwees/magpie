package dtos

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// StartSearchRequest searches a title, or some of a series' episodes. A non-interactive search is the title
// page's Search button: it grabs on its own and ignores the delay.
type StartSearchRequest struct {
	Title       domain.TitleID     `json:"title"`
	Episodes    []domain.EpisodeID `json:"episodes,omitzero"`
	Interactive bool               `json:"interactive"`
	User        domain.Principal
}

type SearchByID struct {
	ID   domain.SearchID `path:"id"`
	User domain.Principal
}

// QualityBucketResponse is one allowed profile item, in profile order.
type QualityBucketResponse struct {
	Name       string `json:"name"`
	QualityIDs []int  `json:"qualityIds"`
	// MeetsCutoff is set on the cutoff item and every item ranked above it.
	MeetsCutoff bool `json:"meetsCutoff"`
}

type SearchProfileResponse struct {
	ID      domain.ProfileID        `json:"id"`
	Name    string                  `json:"name"`
	Cutoff  string                  `json:"cutoff"`
	Buckets []QualityBucketResponse `json:"buckets"`
	// PenalizedFormats are the custom formats the profile scores below zero, such as LQ.
	PenalizedFormats []string `json:"penalizedFormats"`
}

type SearchIndexerResponse struct {
	Name string `json:"name"`
	// Status is PENDING until the indexer answers, then DONE, FAILED or SKIPPED.
	Status  events.IndexerRunStatus `json:"status"`
	Message string                  `json:"message"`
}

type SearchResponse struct {
	SearchID  domain.SearchID         `json:"searchId"`
	Title     domain.TitleID          `json:"title"`
	Trigger   domain.SearchTrigger    `json:"trigger"`
	StartedAt time.Time               `json:"startedAt"`
	Completed bool                    `json:"completed"`
	Cancelled bool                    `json:"cancelled"`
	Profile   SearchProfileResponse   `json:"profile"`
	Indexers  []SearchIndexerResponse `json:"indexers"`
	// Releases are in arrival order; Rank is current.
	Releases []domain.ReleaseDecision `json:"releases"`
}

type GrabRequest struct {
	SearchByID
	ReleaseID domain.ReleaseID `json:"releaseId"`
	// Override grabs a rejected release, skipping the decision engine.
	Override bool `json:"override"`
}

// GrabResponse says where the grab stands. CHECKING: a magnet waits for its file list before any content
// downloads. REJECTED: the release held a Blocked file and Next, if set, is the release grabbed instead.
type GrabResponse struct {
	Status      domain.GrabStatus  `json:"status"`
	Download    *domain.DownloadID `json:"download,omitzero"`
	BlockedFile *string            `json:"blockedFile,omitzero"`
	Next        *domain.DownloadID `json:"next,omitzero"`
}
