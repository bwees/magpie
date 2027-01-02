package whisper

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"magpie/agent/encode"
	"magpie/internal/domain"
	"magpie/internal/utils/srt"
)

const (
	DefaultParakeet = "parakeet-cli"

	// wordPrefix marks a token that starts a word.
	wordPrefix = "▁"
	// parakeet-cli prints times in hundredths of a second.
	parakeetTick = 10 * time.Millisecond

	maxCueCharacters = 84
	maxCueDuration   = 7 * time.Second
	minCueDuration   = time.Second
	// A cue stays on screen this long after its last word.
	cueLinger = 500 * time.Millisecond
	// A pause this long after a sentence, or the longer one anywhere, starts a new cue.
	sentencePause = 200 * time.Millisecond
	speechPause   = time.Second
	sentenceEnds  = ".?!…"
)

// parakeetLanguages are the languages parakeet-tdt-0.6b-v3 transcribes.
var parakeetLanguages = map[domain.Language]bool{
	"bg": true, "cs": true, "da": true, "de": true, "el": true, "en": true, "es": true, "et": true, "fi": true,
	"fr": true, "hr": true, "hu": true, "it": true, "lt": true, "lv": true, "mt": true, "nl": true, "pl": true,
	"pt": true, "ro": true, "ru": true, "sk": true, "sl": true, "sv": true, "uk": true,
}

var (
	parakeetFile  = regexp.MustCompile(`^Processing file: (.+)$`)
	parakeetToken = regexp.MustCompile(`^\s+\[\s*\d+\] id=.* t0=\s*(\d+) t1=\s*(\d+) word_start=\w+ "(.*)"$`)
)

// word is one spoken word with its times from the start of the audio.
type word struct {
	text       string
	start, end time.Duration
}

// parakeet transcribes with NVIDIA Parakeet, which reads each word's time off the audio frame that
// produced it.
func (t *Transcriber) parakeet(ctx context.Context, job Job, chunks []chunk) ([]srt.Cue, error) {
	model, err := t.Models.Parakeet(ctx)
	if err != nil {
		return nil, err
	}
	args := append([]string{"-m", model, "-ps"}, deviceArgs(job.Device)...)
	done := 0
	_, stderr, err := t.run(ctx, encode.Command{
		Name: t.ParakeetCLI,
		Args: append(args, paths(chunks)...),
		OnLine: func(string) {
			done++
			job.report(chunks, done)
		},
	})
	if err != nil {
		return nil, err
	}
	return groupWords(parakeetWords(stderr, chunks)), nil
}

// parakeetWords reads the tokens parakeet-cli lists for each file and joins them into words.
func parakeetWords(output string, chunks []chunk) []word {
	starts := map[string]time.Duration{}
	for _, c := range chunks {
		starts[filepath.Base(c.path)] = c.start
	}
	var words []word
	var offset time.Duration
	for line := range strings.Lines(output) {
		line = strings.TrimRight(line, "\n")
		if file := parakeetFile.FindStringSubmatch(line); file != nil {
			offset = starts[filepath.Base(file[1])]
			continue
		}
		token := parakeetToken.FindStringSubmatch(line)
		if token == nil {
			continue
		}
		end := offset + ticks(token[2])
		if text, starts := strings.CutPrefix(token[3], wordPrefix); starts || len(words) == 0 {
			words = append(words, word{text: text, start: offset + ticks(token[1]), end: end})
			continue
		}
		last := &words[len(words)-1]
		last.text += token[3]
		last.end = end
	}
	return words
}

func ticks(digits string) time.Duration {
	n, _ := strconv.Atoi(digits)
	return time.Duration(n) * parakeetTick
}

// groupWords joins words into cues that end at sentences and pauses.
func groupWords(words []word) []srt.Cue {
	var cues []srt.Cue
	first := 0
	for i := range words {
		if i+1 == len(words) || endsCue(words[i], words[i+1]) {
			cues = append(cues, toCues(words[first:i+1])...)
			first = i + 1
		}
	}
	return linger(cues)
}

func endsCue(w, next word) bool {
	pause := next.start - w.end
	lastLetter, _ := utf8.DecodeLastRuneInString(w.text)
	return pause >= speechPause || pause >= sentencePause && strings.ContainsRune(sentenceEnds, lastLetter)
}

// toCues makes one cue, or halves words that don't fit in one at the longest pause near their middle.
func toCues(words []word) []srt.Cue {
	texts := make([]string, 0, len(words))
	for _, w := range words {
		texts = append(texts, w.text)
	}
	cue := srt.Cue{Start: words[0].start, End: words[len(words)-1].end, Text: strings.Join(texts, " ")}
	if len(words) == 1 || utf8.RuneCountInString(cue.Text) <= maxCueCharacters && cue.End-cue.Start <= maxCueDuration {
		return []srt.Cue{cue}
	}
	middle := max(len(words)/2, 1)
	half := middle
	for i := middle - len(words)/4; i <= middle+len(words)/4; i++ {
		if words[i].start-words[i-1].end > words[half].start-words[half-1].end {
			half = i
		}
	}
	return append(toCues(words[:half]), toCues(words[half:])...)
}

// linger keeps each cue on screen long enough to read, but not into the next one.
func linger(cues []srt.Cue) []srt.Cue {
	for i := range cues {
		cues[i].End = max(cues[i].End+cueLinger, cues[i].Start+minCueDuration)
		if i+1 < len(cues) {
			cues[i].End = min(cues[i].End, cues[i+1].Start)
		}
	}
	return cues
}
