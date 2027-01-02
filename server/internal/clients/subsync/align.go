// Ported from ffsubsync (MIT, Copyright 2019 Stephen Macke). See doc.go for the licence.

package subsync

import (
	"context"
	"math"
	"math/bits"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sync/errgroup"
)

const (
	// frameRate is the number of speech/no-speech frames per second (ffsubsync SAMPLE_RATE).
	frameRate     = 100
	frameDuration = time.Second / frameRate

	// Cues on screen longer than this are signs or credits, not speech (ffsubsync DEFAULT_MAX_SUBTITLE_SECONDS).
	maxCueDuration = 10 * time.Second

	// Frames this close to the best offset belong to its peak, not to the sidelobes.
	peakExclusionFrames = 2 * frameRate

	speechValue    = 1.0
	nonSpeechValue = -1.0

	unitRatio = 1.0
	// A framerate change must score this fraction higher than keeping the subtitle's scale.
	framerateChangeMinGain = 0.01
)

// framerateChanges are the subtitle time scales tried besides 1 (ffsubsync FRAMERATE_RATIOS and their inverses).
var framerateChanges = []float64{
	24 / 23.976, 25 / 23.976, 25 / 24.0,
	23.976 / 24, 23.976 / 25, 24 / 25.0,
}

var (
	markupTag = regexp.MustCompile(`<[^>]+>|\{[^}]*\}`)

	pairedBrackets = map[rune]rune{
		'(': ')', '[': ']',
		'（': '）', '【': '】', '「': '」',
	}

	nonDialogueSymbols = "♪♫♬♩🎵🎶"
)

type alignment struct {
	offsetFrames int
	ratio        float64
	score        float64
	// peakRatio is the peak-to-sidelobe ratio: how many standard deviations the best score
	// stands above the other offsets in the search range.
	peakRatio float64
}

func (a alignment) timing() timing {
	return timing{ratio: a.ratio, offset: time.Duration(a.offsetFrames) * frameDuration}
}

// align finds the subtitle scale and shift whose cue signal best matches the speech signal.
func align(ctx context.Context, speech []float64, cues []cue, maxOffsetFrames int) (alignment, error) {
	ratios := append([]float64{unitRatio}, framerateChanges...)
	speechBits := packSpeech(speech)
	speechSums := prefixSums(speech)
	scores := make([][]float64, len(ratios))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(runtime.GOMAXPROCS(0))
	for i, ratio := range ratios {
		group.Go(func() error {
			subtitle := rasterise(cues, ratio, len(speech)+maxOffsetFrames)
			scores[i] = matchScores(speechBits, speechSums, subtitle, maxOffsetFrames)
			return ctx.Err()
		})
	}
	if err := group.Wait(); err != nil {
		return alignment{}, err
	}

	var best alignment
	for i, ratio := range ratios {
		lag := argmax(scores[i])
		candidate := alignment{offsetFrames: lag - maxOffsetFrames, ratio: ratio, score: scores[i][lag]}
		if ratio == unitRatio || beatsUnitRatio(candidate, best) {
			best = candidate
			best.peakRatio = peakToSidelobe(scores[i], lag)
		}
	}
	return best, nil
}

// beatsUnitRatio reports whether a framerate change scores clearly better than the current best.
// ffsubsync takes the plain maximum; on short clips that lets a 0.1% change win by noise.
func beatsUnitRatio(candidate, best alignment) bool {
	if best.ratio == unitRatio {
		return candidate.score > best.score+framerateChangeMinGain*math.Abs(best.score)
	}
	return candidate.score > best.score
}

// rasterise turns cues into one value per frame: speech while a dialogue cue is on screen.
// Frames from limit on are dropped; no shift in range can line them up with the audio.
func rasterise(cues []cue, ratio float64, limit int) []float64 {
	var last time.Duration
	for _, c := range cues {
		last = max(last, c.end)
	}
	signal := make([]float64, min(toFrame(last, ratio)+1, limit))
	for i := range signal {
		signal[i] = nonSpeechValue
	}
	// Stretched cues are down-weighted so stretching alone can't raise the score (ffsubsync).
	value := 2*min(1/ratio, 1) - 1
	for _, c := range cues {
		if !isDialogue(c) {
			continue
		}
		for f := toFrame(c.start, ratio); f < min(toFrame(c.end, ratio), len(signal)); f++ {
			signal[f] = value
		}
	}
	return signal
}

func toFrame(d time.Duration, ratio float64) int {
	return int(math.Round(d.Seconds() * ratio * frameRate))
}

// isDialogue drops cues that are not someone speaking: empty, bracketed sound descriptions,
// music notes, and long signs.
func isDialogue(c cue) bool {
	if c.end <= c.start || c.end-c.start > maxCueDuration {
		return false
	}
	text := strings.TrimSpace(markupTag.ReplaceAllString(c.text, ""))
	if text == "" {
		return false
	}
	runes := []rune(text)
	if closing, ok := pairedBrackets[runes[0]]; ok && runes[len(runes)-1] == closing {
		return false
	}
	return strings.ContainsFunc(text, func(r rune) bool {
		return !strings.ContainsRune(nonDialogueSymbols, r) && !unicode.IsSpace(r)
	})
}

const (
	wordShift  = 6
	wordFrames = 1 << wordShift
)

// matchScores returns sum(speech[n] * subtitle[n-k]) at k+maxOffset for k in ±maxOffset: the match
// between speech and the subtitle delayed by k frames. Each signal has only two values, so a frame is
// one bit, and counting the frames where both speak gives the sum 64 frames at a time.
func matchScores(speechBits []uint64, speechSums, subtitle []float64, maxOffset int) []float64 {
	scores := make([]float64, 2*maxOffset+1)
	cueBits := make([]uint64, (len(subtitle)+wordFrames-1)/wordFrames)
	cueSums := make([]int, len(subtitle)+1)
	cueValue := nonSpeechValue
	for i, v := range subtitle {
		cueSums[i+1] = cueSums[i]
		if v != nonSpeechValue {
			cueBits[i/wordFrames] |= 1 << (i % wordFrames)
			cueSums[i+1]++
			cueValue = v
		}
	}
	speechFrames := len(speechSums) - 1
	for k := -maxOffset; k <= maxOffset; k++ {
		from, to := max(k, 0), min(speechFrames, len(subtitle)+k)
		if from >= to {
			continue
		}
		both := 0
		for w, cueWord := range cueBits {
			both += bits.OnesCount64(cueWord & window(speechBits, w*wordFrames+k))
		}
		cueFrames := cueSums[to-k] - cueSums[from-k]
		speechInCues := float64(2*both - cueFrames)
		speechOverall := speechSums[to] - speechSums[from]
		scores[k+maxOffset] = (cueValue-nonSpeechValue)*speechInCues + nonSpeechValue*speechOverall
	}
	return scores
}

// window returns the 64 frames that start at frame, which can begin before or end after the signal.
func window(words []uint64, frame int) uint64 {
	index, shift := frame>>wordShift, uint(frame&(wordFrames-1))
	var low, high uint64
	if index >= 0 && index < len(words) {
		low = words[index]
	}
	if index+1 >= 0 && index+1 < len(words) {
		high = words[index+1]
	}
	return low>>shift | high<<(wordFrames-shift)
}

func packSpeech(speech []float64) []uint64 {
	words := make([]uint64, (len(speech)+wordFrames-1)/wordFrames)
	for i, v := range speech {
		if v == speechValue {
			words[i/wordFrames] |= 1 << (i % wordFrames)
		}
	}
	return words
}

func prefixSums(signal []float64) []float64 {
	sums := make([]float64, len(signal)+1)
	for i, v := range signal {
		sums[i+1] = sums[i] + v
	}
	return sums
}

func argmax(values []float64) int {
	best := 0
	for i, v := range values {
		if v > values[best] {
			best = i
		}
	}
	return best
}

func peakToSidelobe(scores []float64, peak int) float64 {
	var sum, sumSquares float64
	n := 0
	for i, v := range scores {
		if abs(i-peak) <= peakExclusionFrames {
			continue
		}
		sum += v
		sumSquares += v * v
		n++
	}
	if n == 0 {
		return 0
	}
	mean := sum / float64(n)
	std := math.Sqrt(max(sumSquares/float64(n)-mean*mean, 0))
	if std == 0 {
		return 0
	}
	return (scores[peak] - mean) / std
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
