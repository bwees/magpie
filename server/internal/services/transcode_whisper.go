package services

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/utils/srt"
)

// whisperParams picks the audio Whisper listens to: the first track in the job's language, else the
// default track, else the first one. ok is false for a file without audio.
func whisperParams(row models.JobRow, info domain.MediaInfo) (agentproto.WhisperParams, bool) {
	isAudio := func(s domain.Stream) bool { return s.Kind == domain.StreamAudio }
	preferences := []func(domain.Stream) bool{
		func(s domain.Stream) bool { return isAudio(s) && s.Language == row.Language },
		func(s domain.Stream) bool { return isAudio(s) && s.Default },
		isAudio,
	}
	for _, prefer := range preferences {
		if i := slices.IndexFunc(info.Streams, prefer); i >= 0 {
			audio := info.Streams[i]
			return agentproto.WhisperParams{
				Language:       row.Language,
				AudioStream:    audio.Index,
				StartOffsetSec: startOffset(info, audio).Seconds(),
				Model:          row.WhisperModel,
			}, true
		}
	}
	return agentproto.WhisperParams{}, false
}

// startOffset is how much later than the video the audio starts. Whisper's cues count from the audio's
// first sample, so the agent adds this to every cue.
func startOffset(info domain.MediaInfo, audio domain.Stream) time.Duration {
	video, ok := domain.FirstVideo(info)
	if !ok {
		return 0
	}
	return (audio.StartTime - video.StartTime).Std()
}

// checkWhisper accepts an uploaded subtitle that matches the agent's digest and parses with at least
// one cue. Subtitles moves the staged file to its sidecar path.
func (s *TranscodeService) checkWhisper(row models.JobRow) (verdict, *failure, error) {
	fail := func(f failure) (verdict, *failure, error) { return verdict{}, &f, nil }
	result, err := row.JobResult()
	if err != nil {
		return verdict{}, nil, err
	}
	if result.Verify.SHA256 != row.OutputSHA256 {
		return fail(retryable(ReasonDigestMismatch))
	}
	content, err := os.ReadFile(row.StagingPath)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(retryable(ReasonUploadMissing))
	}
	if err != nil {
		return verdict{}, nil, err
	}
	cues, err := srt.Parse(content)
	if err != nil {
		return fail(final(ReasonBadSubtitle))
	}
	if len(cues) == 0 {
		return fail(final(ReasonNoCues))
	}
	completed := events.WhisperCompleted{Job: row.ID, MediaFile: row.MediaFileID, Language: row.Language, StagedPath: row.StagingPath}
	return verdict{state: domain.JobStateCompleted, event: completed}, nil, nil
}
