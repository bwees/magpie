package whisper

import (
	"slices"
	"testing"
	"time"
)

func TestGroupWords(t *testing.T) {
	at := func(text string, start, end int) word {
		return word{text: text, start: time.Duration(start) * time.Millisecond, end: time.Duration(end) * time.Millisecond}
	}
	cases := []struct {
		name  string
		words []word
		want  []string
	}{
		{"a pause after a sentence", []word{at("Yes.", 0, 300), at("No.", 500, 800)}, []string{"Yes.", "No."}},
		{"no pause after a short form", []word{at("Mr.", 0, 300), at("Robot", 350, 800)}, []string{"Mr. Robot"}},
		{"a long pause inside a sentence", []word{at("and", 0, 300), at("then", 1300, 1500)}, []string{"and", "then"}},
		{"long speech, at its longest pause", []word{at("a", 0, 1000), at("b", 1000, 2000), at("c", 2000, 5000), at("d", 5100, 7500)}, []string{"a b c", "d"}},
	}
	for _, c := range cases {
		cues := groupWords(c.words)
		var got []string
		for i, cue := range cues {
			got = append(got, cue.Text)
			if i > 0 && cue.Start < cues[i-1].End {
				t.Errorf("%s: cue %d starts before the last one ends", c.name, i)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: cues = %q, want %q", c.name, got, c.want)
		}
	}
}
