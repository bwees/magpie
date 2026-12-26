package domain

import (
	"slices"
)

// StagedNeededStates are the states in which a job may still need its staged file: an upload that can
// resume, an output waiting for the server's check or Library's swap, or a Whisper subtitle that
// Subtitles hasn't moved yet.
var StagedNeededStates = append(slices.Clone(OpenStates), JobStateCompleted)
