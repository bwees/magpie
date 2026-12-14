package activity

import (
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"
)

const (
	reasonFoundByScan     = "Found by a library scan"
	reasonMigrated        = "Imported from Sonarr or Radarr"
	reasonMissingSubtitle = "No subtitles for "
)

// stepRecord is what an event recorded about one step. Only events store records, so a step that never
// ran has the zero record.
type stepRecord struct {
	State   api.StepState   `json:"state,omitempty"`
	At      *time.Time      `json:"at,omitempty"`
	Reason  string          `json:"reason,omitempty"`
	Release string          `json:"release,omitempty"`
	Agent   *domain.AgentID `json:"agent,omitempty"`
	Job     *domain.JobID   `json:"job,omitempty"`
}

type stepRecords struct {
	Download  stepRecord `json:"download"`
	Import    stepRecord `json:"import"`
	Subtitles stepRecord `json:"subtitles"`
	Transcode stepRecord `json:"transcode"`
}

// reached records that a step reached state at the event's time.
func reached(state api.StepState, at time.Time, reason string) stepRecord {
	return stepRecord{State: state, At: &at, Reason: reason}
}

func (r stepRecord) step() api.Step {
	state := r.State
	if state == "" {
		state = api.StepNone
	}
	return api.Step{State: state, At: r.At, Reason: r.Reason, Release: r.Release, Agent: r.Agent, Job: r.Job}
}

func (s stepRecords) steps() api.Steps {
	return api.Steps{
		Download: s.Download.step(), Import: s.Import.step(), Subtitles: s.Subtitles.step(), Transcode: s.Transcode.step(),
	}
}

// skippedDownload is the download step of a file that came from somewhere other than a Magpie download.
// ok is false for a downloaded file.
func skippedDownload(origin domain.Origin) (stepRecord, bool) {
	switch origin {
	case domain.OriginLibraryScan:
		return stepRecord{State: api.StepSkipped, Reason: reasonFoundByScan}, true
	case domain.OriginMigration:
		return stepRecord{State: api.StepSkipped, Reason: reasonMigrated}, true
	default:
		return stepRecord{}, false
	}
}

// subtitlesSettled is the subtitles step once Subtitles settled the file's coverage.
func subtitlesSettled(at time.Time, missing []domain.Language) stepRecord {
	if len(missing) == 0 {
		return reached(api.StepDone, at, "")
	}
	return reached(api.StepFailed, at, reasonMissingSubtitle+languages(missing))
}
