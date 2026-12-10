// Copyright (C) Magpie contributors.
// SPDX-License-Identifier: GPL-3.0-or-later

package parse

import (
	"regexp"
	"strings"
)

// Feature is a picture or sound feature that a release name tags.
type Feature string

const (
	FeatureDolbyVision   Feature = "DOLBY_VISION"
	FeatureHDR           Feature = "HDR"
	FeatureAtmos         Feature = "ATMOS"
	FeatureLosslessAudio Feature = "LOSSLESS_AUDIO"
)

var featurePatterns = []struct {
	feature Feature
	re      *regexp.Regexp
}{
	{FeatureDolbyVision, regexp.MustCompile(`(?i)\b(DV|DoVi|Dolby[ .-]?Vision)\b`)},
	{FeatureHDR, regexp.MustCompile(`(?i)\b(HDR(10)?(\+|Plus)?|HLG)\b`)},
	{FeatureAtmos, regexp.MustCompile(`(?i)\bAtmos\b`)},
	{FeatureLosslessAudio, regexp.MustCompile(`(?i)\b(TrueHD|DTS[ .-]?HD[ .-]?MA|DTS[ .-]?X|FLAC|L?PCM)(\d|\b)`)},
}

// features lists the features a release name tags, in the order of the Feature constants.
func features(name string) []Feature {
	// Regexp word boundaries count "_" as part of a word, so "_DV_" would not match.
	spaced := strings.ReplaceAll(name, "_", " ")
	found := []Feature{}
	for _, p := range featurePatterns {
		if p.re.MatchString(spaced) {
			found = append(found, p.feature)
		}
	}
	return found
}
