package encode

import (
	"errors"
	"math"
	"testing"
)

func readTimeline(t *testing.T, packets []string) timeline {
	t.Helper()
	r := newTimelineReader(0, 1)
	for _, p := range packets {
		r.line(p)
	}
	read, err := r.timeline(25)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// The cases are at 25 fps, so a frame lasts 0.04 s. Stream 0 is the video, stream 1 the audio.
func TestCompareTimelines(t *testing.T) {
	audio := []string{"1,0.00,0.00,0.08,K__", "1,0.08,0.08,0.08,K__"}
	output := append([]string{"0,0.00,N/A,0.04,K__", "0,0.04,N/A,0.04,___", "0,0.08,N/A,0.04,___", "0,0.12,N/A,0.04,___"}, audio...)
	for name, c := range map[string]struct {
		source  []string
		longer  float64
		missing int
		drift   float64
	}{
		"the same":                     {source: output},
		"frames that share a time":     {source: append([]string{"0,0.00,0.00,0.04,K__", "0,0.04,0.04,0.04,___", "0,0.04,0.04,0.04,___", "0,0.08,0.08,0.04,___", "0,0.12,0.12,0.04,___"}, audio...)},
		"a frame stored as two fields": {source: append([]string{"0,0.00,0.00,0.04,K__", "0,0.04,0.04,0.02,___", "0,0.06,0.06,0.02,___", "0,0.08,0.08,0.04,___", "0,0.12,0.12,0.04,___"}, audio...)},
		"packets before an edit list":  {source: append([]string{"0,-0.08,N/A,0.04,KD_", "0,-0.04,N/A,0.04,_D_", "1,-0.08,N/A,0.08,KD_"}, output...)},
		"everything starts late":       {source: []string{"0,5.00,5.00,0.04,K__", "0,5.04,5.04,0.04,___", "0,5.08,5.08,0.04,___", "0,5.12,5.12,0.04,___", "1,5.00,5.00,0.08,K__", "1,5.08,5.08,0.08,K__"}},
		"only the video starts late":   {source: append([]string{"0,5.00,5.00,0.04,K__", "0,5.04,5.04,0.04,___", "0,5.08,5.08,0.04,___", "0,5.12,5.12,0.04,___"}, audio...), drift: 5},
		"decode times only, as in AVI": {source: append([]string{"0,N/A,0.00,0.04,K__", "0,N/A,0.04,0.04,___", "0,N/A,0.08,0.04,___", "0,N/A,0.12,0.04,___"}, audio...)},
		"packets out of display order": {source: append([]string{"0,0.00,0.00,0.04,K__", "0,0.12,0.04,0.04,___", "0,0.04,0.08,0.04,___", "0,0.08,0.12,0.04,___"}, audio...)},
		"two frames lost at the end":   {source: append([]string{"0,0.16,N/A,0.04,___", "0,0.20,N/A,0.04,___"}, output...), longer: -0.08, missing: 2},
		"no audio":                     {source: output[:4]},
	} {
		t.Run(name, func(t *testing.T) {
			source, encoded := readTimeline(t, c.source), readTimeline(t, output)
			if got := encoded.seconds() - source.seconds(); math.Abs(got-c.longer) > 0.001 {
				t.Errorf("output runs %.3f s longer, want %.3f", got, c.longer)
			}
			if got := missing(source, encoded); got != c.missing {
				t.Errorf("missing = %d, want %d", got, c.missing)
			}
			if got := drift(source, encoded); math.Abs(got-c.drift) > 0.001 {
				t.Errorf("audio plays %.3f s later, want %.3f", got, c.drift)
			}
		})
	}
}

// Frames the source shows at one time get times of their own, which makes up the total of a hole elsewhere.
func TestSpareFramesDontHideAHole(t *testing.T) {
	at := func(frames ...int) timeline {
		shown := map[int]struct{}{}
		for _, f := range frames {
			shown[f] = struct{}{}
		}
		return timeline{shown: shown}
	}

	if got := missing(at(0, 3, 10, 11, 12, 13, 14, 15, 16), at(0, 1, 2, 3, 4, 5, 6, 7, 16)); got != 4 {
		t.Fatalf("missing = %d, want the 4 frames with none near them", got)
	}
}

func TestATimelineNeedsVideoTimes(t *testing.T) {
	r := newTimelineReader(0, noAudio)
	r.line("0,N/A,N/A,0.04,K__")
	if _, err := r.timeline(25); !errors.Is(err, errNoVideoTimes) {
		t.Fatalf("err = %v, want errNoVideoTimes", err)
	}
}
