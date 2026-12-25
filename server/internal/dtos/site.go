package dtos

import (
	"time"
)

type AboutResponse struct {
	// Version is the release, or "dev" for a local build.
	Version string `json:"version"`
	// BuildDate is absent when the build did not record it.
	BuildDate *time.Time `json:"buildDate,omitzero"`
}
