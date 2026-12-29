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
	packetFields = 5
	noAudio      = -1
)

// timeline is when an input's video is on screen. Packets don't compare between files: interlaced video
// can store a frame as two of them, and some files give several frames the same time.
type timeline struct {
	first, end float64
	// audioEnd is when the last packet of the audio track to compare with starts, or -Inf without one.
	audioEnd float64
	// shown holds each frame time that has a picture, counted in frames from the first.
	shown map[int]struct{}
}

func (t timeline) seconds() float64 { return t.end - t.first }

// drift is how many seconds later the output plays its audio against the video. The audio is a copy, so its
// last packet marks the same moment in both files; its first doesn't, since a copy keeps the packets an
// edit list hides. The video may lack a few frames at one end, so the end that fits better counts.
func drift(source, output timeline) float64 {
	if math.IsInf(source.audioEnd, 0) || math.IsInf(output.audioEnd, 0) {
		return 0
	}
	audio := output.audioEnd - source.audioEnd
	fromStart, fromEnd := audio-(output.first-source.first), audio-(output.end-source.end)
	if math.Abs(fromStart) < math.Abs(fromEnd) {
		return fromStart
	}
	return fromEnd
}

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

// timeline reads the packets of an input's video stream and of the audio stream it is compared with.
func (e *Encoder) timeline(ctx context.Context, in Input, video, audio int, fps float64) (timeline, error) {
	args := append([]string{"-v", "error", "-show_entries", "packet=stream_index,pts_time,dts_time,duration_time,flags",
		"-of", "csv=p=0"}, in.Args...)
	r := newTimelineReader(video, audio)
	_, stderr, err := e.Runner.Run(ctx, Command{Name: e.FFprobe, Args: append(args, in.Path), OnLine: r.line})
	if err != nil {
		return timeline{}, fmt.Errorf("ffprobe %s: %w: %s", in.Path, err, firstLine(stderr))
	}
	return r.timeline(fps)
}

type timelineReader struct {
	video, audio string
	read         timeline
	starts       []float64
}

func newTimelineReader(video, audio int) *timelineReader {
	return &timelineReader{
		video: strconv.Itoa(video), audio: strconv.Itoa(audio),
		read: timeline{first: math.Inf(1), end: math.Inf(-1), audioEnd: math.Inf(-1), shown: map[int]struct{}{}},
	}
}

func (r *timelineReader) line(packet string) {
	fields := strings.Split(strings.TrimSpace(packet), ",")
	if len(fields) < packetFields || (fields[0] != r.video && fields[0] != r.audio) {
		return
	}
	start, err := strconv.ParseFloat(cmp.Or(strings.TrimPrefix(fields[1], notAvailable), fields[2]), 64)
	if err != nil {
		return
	}
	length, _ := strconv.ParseFloat(fields[3], 64)
	switch {
	case fields[0] == r.audio:
		r.read.audioEnd = max(r.read.audioEnd, start)
	case !strings.Contains(fields[4], discardFlag):
		r.read.first, r.read.end = min(r.read.first, start), max(r.read.end, start+length)
		r.starts = append(r.starts, start)
	}
}

func (r *timelineReader) timeline(fps float64) (timeline, error) {
	if len(r.starts) == 0 {
		return timeline{}, errNoVideoTimes
	}
	for _, start := range r.starts {
		r.read.shown[int(math.Round((start-r.read.first)*fps))] = struct{}{}
	}
	return r.read, nil
}
