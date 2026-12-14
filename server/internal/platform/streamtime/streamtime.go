// Package streamtime reads a stream's length from ffprobe output.
package streamtime

import (
	"strconv"
	"strings"
	"time"
)

// durationTag is the tag Matroska muxers write per stream, as HH:MM:SS.fraction. ffprobe reports
// no duration field for Matroska streams.
const durationTag = "DURATION"

const (
	clockParts    = 3
	secondsPerMin = 60
)

// Of returns a stream's length from ffprobe's duration field, else from its DURATION tag. It returns 0
// when the stream has neither.
func Of(duration string, tags map[string]string) time.Duration {
	if seconds, err := strconv.ParseFloat(duration, 64); err == nil && seconds > 0 {
		return time.Duration(seconds * float64(time.Second))
	}
	for key, value := range tags {
		if name, _, _ := strings.Cut(key, "-"); strings.EqualFold(name, durationTag) {
			return clock(value)
		}
	}
	return 0
}

func clock(value string) time.Duration {
	parts := strings.Split(value, ":")
	if len(parts) != clockParts {
		return 0
	}
	var seconds float64
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n < 0 {
			return 0
		}
		seconds = seconds*secondsPerMin + n
	}
	return time.Duration(seconds * float64(time.Second))
}
