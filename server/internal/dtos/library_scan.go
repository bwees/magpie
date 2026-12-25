package dtos

import (
	"time"
)

// LibraryScanResponse is the last library scan and the folders scans have found.
type LibraryScanResponse struct {
	Running    bool       `json:"running"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// Error says why the last scan stopped early; empty when it finished.
	Error string `json:"error"`
	// Reported is how many folders the last scan reported or relinked.
	Reported int `json:"reported"`
	// Found counts every folder scans have reported; Linked those whose files are in the library, Ignored
	// those matched but without a playable video.
	Found         int  `json:"found"`
	Linked        int  `json:"linked"`
	Ignored       int  `json:"ignored"`
	RenameMatched bool `json:"renameMatched"`
}

type ScanOptionsRequest struct {
	// RenameMatched moves a matched folder's videos and sidecars to the fixed naming.
	RenameMatched bool `json:"renameMatched"`
}
