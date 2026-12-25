// Package streamtime measures when a file's video ends. Container lengths include every stream, and
// many files carry no length per stream, so the last video packet is the one measure every file has.
package streamtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

var ErrNoVideoTimes = errors.New("the file has no video packets with a time")

// pastTheEnd is a time in seconds no file reaches. A seek to it lands on the last keyframe.
const pastTheEnd = "999999"

// VideoEndArgs are the ffprobe arguments that print what VideoEnd reads, before the input. The V
// specifier leaves out cover art.
func VideoEndArgs() []string {
	return []string{"-v", "error", "-select_streams", "V:0", "-read_intervals", pastTheEnd,
		"-show_entries", "packet=pts_time,dts_time,duration_time:format=start_time", "-print_format", "json"}
}

// VideoEnd is when the last video packet ends, counted from the file's start time as ffmpeg does when
// it transcodes.
func VideoEnd(stdout []byte) (time.Duration, error) {
	var out struct {
		Packets []struct {
			Time       string `json:"pts_time"`
			DecodeTime string `json:"dts_time"` // all that AVI has
			Duration   string `json:"duration_time"`
		} `json:"packets"`
		Format struct {
			StartTime string `json:"start_time"`
		} `json:"format"`
	}
	if err := json.Unmarshal(stdout, &out); err != nil {
		return 0, fmt.Errorf("decoding ffprobe packets: %w", err)
	}
	var ends []time.Duration
	for _, p := range out.Packets {
		if start := cmp.Or(p.Time, p.DecodeTime); start != "" {
			ends = append(ends, seconds(start)+seconds(p.Duration))
		}
	}
	if len(ends) == 0 {
		return 0, ErrNoVideoTimes
	}
	return slices.Max(ends) - seconds(out.Format.StartTime), nil
}

// seconds reads one of ffprobe's times, 0 when it left the time out.
func seconds(value string) time.Duration {
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}
