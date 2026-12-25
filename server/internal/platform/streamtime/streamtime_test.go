package streamtime

import (
	"errors"
	"testing"
	"time"
)

func TestVideoEnd(t *testing.T) {
	cases := []struct {
		name   string
		stdout string
		want   time.Duration
		err    error
	}{
		{"packets out of display order", `{"packets":[{"pts_time":"9.5","duration_time":"0.5"},{"pts_time":"9.0","duration_time":"0.5"}],"format":{"start_time":"0.000000"}}`, 10 * time.Second, nil},
		{"a file that doesn't start at zero", `{"packets":[{"pts_time":"11.4"}],"format":{"start_time":"1.4"}}`, 10 * time.Second, nil},
		{"no video", `{"packets":[],"format":{}}`, 0, ErrNoVideo},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := VideoEnd([]byte(c.stdout)); got != c.want || !errors.Is(err, c.err) {
				t.Fatalf("VideoEnd = %v, %v; want %v, %v", got, err, c.want, c.err)
			}
		})
	}
}
