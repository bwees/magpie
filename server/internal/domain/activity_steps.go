package domain

import (
	"time"
)

// StepRecord is what an event recorded about one step. Only events store records, so a step that never
// ran has the zero record.
type StepRecord struct {
	State   PipelineStepState `json:"state,omitempty"`
	At      *time.Time        `json:"at,omitempty"`
	Reason  string            `json:"reason,omitempty"`
	Release string            `json:"release,omitempty"`
	Agent   *AgentID          `json:"agent,omitempty"`
	Job     *JobID            `json:"job,omitempty"`
}

type StepRecords struct {
	Download  StepRecord `json:"download"`
	Import    StepRecord `json:"import"`
	Subtitles StepRecord `json:"subtitles"`
	Transcode StepRecord `json:"transcode"`
}

func (r StepRecord) step() PipelineStep {
	state := r.State
	if state == "" {
		state = StepNone
	}
	return PipelineStep{State: state, At: r.At, Reason: r.Reason, Release: r.Release, Agent: r.Agent, Job: r.Job}
}

func (s StepRecords) Steps() PipelineSteps {
	return PipelineSteps{
		Download: s.Download.step(), Import: s.Import.step(), Subtitles: s.Subtitles.step(), Transcode: s.Transcode.step(),
	}
}
