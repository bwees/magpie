package whisper

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

func TestChunksEndAtPausesAndKeepAllTheAudio(t *testing.T) {
	const loud, pauseStart, pauseEnd = 8000, 20 * sampleRate, 21 * sampleRate
	samples := make([]int16, 40*sampleRate)
	for i := range samples {
		if i < pauseStart || i >= pauseEnd {
			samples[i] = loud
		}
	}
	var pcm bytes.Buffer
	if err := binary.Write(&pcm, binary.LittleEndian, samples); err != nil {
		t.Fatal(err)
	}
	audio := bytes.Clone(pcm.Bytes())

	chunks, err := split(&pcm, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 || chunks[1].start < 20*time.Second || chunks[1].start > 21*time.Second {
		t.Fatalf("chunks = %+v, want a second one that starts in the pause at 20 s", chunks)
	}
	var joined []byte
	for _, c := range chunks {
		wav, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		_, data, _ := bytes.Cut(wav, []byte("data"))
		joined = append(joined, data[4:]...)
	}
	if !bytes.Equal(joined, audio) {
		t.Fatalf("the chunks hold %d bytes, want all %d unchanged", len(joined), len(audio))
	}
}
