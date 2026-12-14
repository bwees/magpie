package streamtime

import (
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	cases := []struct {
		name     string
		duration string
		tags     map[string]string
		want     time.Duration
	}{
		{"the duration field", "12.5", map[string]string{"DURATION": "00:00:01.000000000"}, 12500 * time.Millisecond},
		{"a Matroska tag", "N/A", map[string]string{"DURATION": "00:23:42.004000000"}, 1422004 * time.Millisecond},
		{"a tag with a language", "", map[string]string{"DURATION-eng": "01:00:00.5"}, time.Hour + 500*time.Millisecond},
		{"no length", "N/A", map[string]string{"language": "eng"}, 0},
		{"a broken tag", "", map[string]string{"DURATION": "23:42"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Of(c.duration, c.tags); got != c.want {
				t.Fatalf("Of(%q, %v) = %v, want %v", c.duration, c.tags, got, c.want)
			}
		})
	}
}
