package encode

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var errNoVideoTimes = errors.New("the file has no video packets with a time")

const (
	notAvailable = "N/A"
	// discardFlag marks a packet the container hides, such as one before an MP4 edit list's start.
	discardFlag  = "D"
	packetFields = 4
)

// timeline is when an input's video is on screen. Packets don't compare between files: interlaced video
// can store a frame as two of them, and some files give several frames the same time.
type timeline struct {
	first, end float64
	// shown holds each frame time that has a picture, counted in frames from the first.
	shown map[int]struct{}
}

func (t timeline) seconds() float64 { return t.end - t.first }

// maxShift is how many frames ffmpeg may move a frame when it spreads out frames that share a time.
const maxShift = 2

// missing is how many frames the output lacks. The totals find frames lost all through the file. They can
// hide a hole, since frames that share a time in the source get times of their own in the output, so the
// source's frame times with no picture near them count too.
func missing(source, output timeline) int {
	holes := 0
	for at := range source.shown {
		covered := false
		for near := at - maxShift; near <= at+maxShift && !covered; near++ {
			_, covered = output.shown[near]
		}
		if !covered {
			holes++
		}
	}
	return max(holes, len(source.shown)-len(output.shown))
}

func (e *Encoder) timeline(ctx context.Context, in Input, fps float64) (timeline, error) {
	args := append([]string{"-v", "error", "-select_streams", "V:0", "-show_entries", "packet=pts_time,dts_time,duration_time,flags",
		"-of", "csv=p=0"}, in.Args...)
	stdout, stderr, err := e.Runner.Run(ctx, Command{Name: e.FFprobe, Args: append(args, in.Path)})
	if err != nil {
		return timeline{}, fmt.Errorf("ffprobe %s: %w: %s", in.Path, err, firstLine(stderr))
	}
	return parseTimeline(stdout, fps)
}

func parseTimeline(packets string, fps float64) (timeline, error) {
	t := timeline{first: math.Inf(1), end: math.Inf(-1), shown: map[int]struct{}{}}
	var starts []float64
	for line := range strings.Lines(packets) {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if len(fields) < packetFields || strings.Contains(fields[3], discardFlag) {
			continue
		}
		start, err := strconv.ParseFloat(cmp.Or(strings.TrimPrefix(fields[0], notAvailable), fields[1]), 64)
		if err != nil {
			continue
		}
		length, _ := strconv.ParseFloat(fields[2], 64)
		t.first, t.end = min(t.first, start), max(t.end, start+length)
		starts = append(starts, start)
	}
	if len(starts) == 0 {
		return timeline{}, errNoVideoTimes
	}
	for _, start := range starts {
		t.shown[int(math.Round((start-t.first)*fps))] = struct{}{}
	}
	return t, nil
}
