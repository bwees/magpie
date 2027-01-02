package whisper

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	sampleRate     = 16000
	bytesPerSample = 2
	bytesPerSecond = sampleRate * bytesPerSample

	framesPerSecond = 100
	bytesPerFrame   = bytesPerSecond / framesPerSecond
	// pauseFrames is how long a cut's surroundings must be quiet, so that a cut doesn't split a word.
	pauseFrames = 30

	// Whisper hears 30 s at a time, and Parakeet skips speech in longer chunks.
	chunkLimit = 29 * bytesPerSecond
	// A chunk is at least this long, and ends at the quietest pause after it.
	chunkMinimum = 17 * bytesPerSecond
)

type chunk struct {
	path  string
	start time.Duration
}

// split writes 16 kHz mono PCM into WAV files that end at pauses.
func split(pcm io.Reader, dir string) ([]chunk, error) {
	buffer := make([]byte, chunkLimit)
	var chunks []chunk
	var start time.Duration
	kept := 0
	for {
		read, err := io.ReadFull(pcm, buffer[kept:])
		last := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		if err != nil && !last {
			return nil, err
		}
		filled := kept + read
		cut := filled
		if !last {
			cut = quietestPause(buffer, chunkMinimum)
		}
		if cut > 0 {
			path := filepath.Join(dir, fmt.Sprintf("chunk-%04d.wav", len(chunks)))
			if err := writeWAV(path, buffer[:cut]); err != nil {
				return nil, err
			}
			chunks = append(chunks, chunk{path: path, start: start})
			start += time.Duration(cut) * time.Second / bytesPerSecond
		}
		if last {
			return chunks, nil
		}
		kept = copy(buffer, buffer[cut:filled])
	}
}

// quietestPause is the byte offset of the middle of the quietest pause that starts at from or later.
func quietestPause(pcm []byte, from int) int {
	var window, quietest float64
	best := from
	for end := from + bytesPerFrame; end <= len(pcm); end += bytesPerFrame {
		window += energy(pcm[end-bytesPerFrame : end])
		begin := end - pauseFrames*bytesPerFrame
		if begin < from {
			continue
		}
		if begin == from || window < quietest {
			best, quietest = begin, window
		}
		window -= energy(pcm[begin : begin+bytesPerFrame])
	}
	return best + pauseFrames/2*bytesPerFrame
}

func energy(frame []byte) float64 {
	var sum float64
	for i := 0; i < len(frame); i += bytesPerSample {
		sample := float64(int16(binary.LittleEndian.Uint16(frame[i:])))
		sum += sample * sample
	}
	return sum
}

func writeWAV(path string, pcm []byte) error {
	const (
		headerAfterSize = 36
		formatSize      = 16
		formatPCM       = 1
		channels        = 1
		bitsPerSample   = 8 * bytesPerSample
	)
	var file bytes.Buffer
	for _, field := range []any{
		[]byte("RIFF"), uint32(headerAfterSize + len(pcm)), []byte("WAVEfmt "),
		uint32(formatSize), uint16(formatPCM), uint16(channels), uint32(sampleRate), uint32(bytesPerSecond),
		uint16(bytesPerSample), uint16(bitsPerSample), []byte("data"), uint32(len(pcm)), pcm,
	} {
		if err := binary.Write(&file, binary.LittleEndian, field); err != nil {
			return err
		}
	}
	return os.WriteFile(path, file.Bytes(), outputPerm)
}
