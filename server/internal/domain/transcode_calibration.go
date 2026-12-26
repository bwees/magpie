package domain

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// The calibration table maps each quality preset to every encoder's own quality value. It ships in the
// binary and isn't user data; its version is part of the policy hash.
//
//go:embed calibration.json
var calibrationJSON []byte

// QualityKnob is the encoder option that sets quality, and its range. Lower values mean higher quality
// on every encoder Magpie uses.
type QualityKnob struct {
	Arg string `json:"arg"`
	Min int    `json:"min"`
	Max int    `json:"max"`
}

func (k QualityKnob) Contains(value int) bool {
	return value >= k.Min && value <= k.Max
}

// EncoderCalibration is one encoder's fixed options and its quality value per preset.
type EncoderCalibration struct {
	Quality QualityKnob             `json:"quality"`
	Args    map[string]string       `json:"args"`
	Presets map[TranscodePreset]int `json:"presets"`
}

var Calibration = mustParseCalibration(calibrationJSON)

func mustParseCalibration(raw []byte) calibrationTable {
	var table calibrationTable
	if err := json.Unmarshal(raw, &table); err != nil {
		panic(fmt.Sprintf("transcode: the embedded calibration table doesn't parse: %v", err))
	}
	return table
}
