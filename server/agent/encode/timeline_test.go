package encode

import (
	"errors"
	"math"
	"testing"
)

// The cases are at 25 fps, so a frame lasts 0.04 s.
func TestCompareTimelines(t *testing.T) {
	const fps, output = 25, "0.00,N/A,0.04,K__\n0.04,N/A,0.04,___\n0.08,N/A,0.04,___\n0.12,N/A,0.04,___\n"
	for name, c := range map[string]struct {
		source  string
		longer  float64
		missing int
	}{
		"the same":                       {source: output},
		"frames that share a time":       {source: "0.00,0.00,0.04,K__\n0.04,0.04,0.04,___\n0.04,0.04,0.04,___\n0.08,0.08,0.04,___\n0.12,0.12,0.04,___\n"},
		"a frame stored as two fields":   {source: "0.00,0.00,0.04,K__\n0.04,0.04,0.02,___\n0.06,0.06,0.02,___\n0.08,0.08,0.04,___\n0.12,0.12,0.04,___\n"},
		"packets before an edit list":    {source: "-0.08,N/A,0.04,KD_\n-0.04,N/A,0.04,_D_\n" + output},
		"a video that starts late":       {source: "5.00,5.00,0.04,K__\n5.04,5.04,0.04,___\n5.08,5.08,0.04,___\n5.12,5.12,0.04,___\n"},
		"decode times only, as in AVI":   {source: "N/A,0.00,0.04,K__\nN/A,0.04,0.04,___\nN/A,0.08,0.04,___\nN/A,0.12,0.04,___\n"},
		"packets out of display order":   {source: "0.00,0.00,0.04,K__\n0.12,0.04,0.04,___\n0.04,0.08,0.04,___\n0.08,0.12,0.04,___\n"},
		"an output that lost two frames": {source: output + "0.16,N/A,0.04,___\n0.20,N/A,0.04,___\n", longer: -0.08, missing: 2},
	} {
		t.Run(name, func(t *testing.T) {
			source, sourceErr := parseTimeline(c.source, fps)
			encoded, err := parseTimeline(output, fps)
			if err != nil || sourceErr != nil {
				t.Fatal(sourceErr, err)
			}
			if got := encoded.seconds() - source.seconds(); math.Abs(got-c.longer) > 0.001 {
				t.Errorf("output runs %.3f s longer, want %.3f", got, c.longer)
			}
			if got := missing(source, encoded); got != c.missing {
				t.Errorf("missing = %d, want %d", got, c.missing)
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
	if _, err := parseTimeline("N/A,N/A,0.04,K__\n", 25); !errors.Is(err, errNoVideoTimes) {
		t.Fatalf("err = %v, want errNoVideoTimes", err)
	}
}
