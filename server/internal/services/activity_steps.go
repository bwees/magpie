package services

import (
	"time"

	"magpie/internal/domain"
)

const (
	reasonFoundByScan     = "Found by a library scan"
	reasonMigrated        = "Imported from Sonarr or Radarr"
	reasonMissingSubtitle = "No subtitles for "
)

// reached records that a step reached state at the event's time.
func reached(state domain.PipelineStepState, at time.Time, reason string) domain.StepRecord {
	return domain.StepRecord{State: state, At: &at, Reason: reason}
}

// skippedDownload is the download step of a file that came from somewhere other than a Magpie download.
// ok is false for a downloaded file.
func skippedDownload(origin domain.Origin) (domain.StepRecord, bool) {
	switch origin {
	case domain.OriginLibraryScan:
		return domain.StepRecord{State: domain.StepSkipped, Reason: reasonFoundByScan}, true
	case domain.OriginMigration:
		return domain.StepRecord{State: domain.StepSkipped, Reason: reasonMigrated}, true
	default:
		return domain.StepRecord{}, false
	}
}

// subtitlesSettled is the subtitles step once Subtitles settled the file's coverage.
func subtitlesSettled(at time.Time, missing []domain.Language) domain.StepRecord {
	if len(missing) == 0 {
		return reached(domain.StepDone, at, "")
	}
	return reached(domain.StepFailed, at, reasonMissingSubtitle+languages(missing))
}
