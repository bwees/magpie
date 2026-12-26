package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

const (
	// A failure of the check itself, such as a busy database, is tried again before the job stays VERIFYING.
	verifyAttempts = 4
	verifyTimeout  = 10 * time.Minute
)

// VerifyUpload runs the server's checks on an uploaded output.
type VerifyUpload struct {
	Job domain.JobID `json:"job"`
}

// verdict is where a job that passed the server's checks goes next, and what it publishes.
type verdict struct {
	state domain.JobState
	event domain.Message
}

// VerifyUpload checks an uploaded output. A transcode must match the digest the agent reported, have the
// codec, bit depth and duration ffprobe reads, and come from the source still leased; it then publishes
// TranscodeVerified for Library to swap in. A Whisper subtitle must parse with at least one cue; it then
// publishes WhisperCompleted and the job is done.
func (s *TranscodeService) VerifyUpload(ctx context.Context, job VerifyUpload) error {
	row, err := repositories.JobIn(s.db.Conn(ctx), job.Job)
	if errors.Is(err, repositories.ErrJobNotFound) || (err == nil && row.State != domain.JobStateVerifying) {
		return nil
	}
	if err != nil {
		return err
	}
	next, f, err := s.check(ctx, row)
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		if f != nil {
			return s.failAttempt(ctx, row, *f)
		}
		now := s.now()
		changes := map[string]any{"state": next.state, "progress": 1, "updated_at": now}
		if next.state == domain.JobStateCompleted {
			changes["finished_at"] = now
		}
		moved, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{domain.JobStateVerifying}, changes)
		if err != nil || !moved {
			return err
		}
		return s.events.Publish(ctx, next.event)
	})
}

// check returns where the job goes next, or the failure that ends the attempt. err is for trouble a
// retry of the job may get past.
func (s *TranscodeService) check(ctx context.Context, row models.JobRow) (verdict, *failure, error) {
	if row.Kind == domain.JobKindWhisper {
		return s.checkWhisper(row)
	}
	verified, f, err := s.checkTranscode(ctx, row)
	return verdict{state: domain.JobStateVerified, event: verified}, f, err
}

func (s *TranscodeService) checkTranscode(ctx context.Context, row models.JobRow) (events.TranscodeVerified, *failure, error) {
	fail := func(f failure) (events.TranscodeVerified, *failure, error) {
		return events.TranscodeVerified{}, &f, nil
	}
	result, err := row.JobResult()
	if err != nil {
		return events.TranscodeVerified{}, nil, err
	}
	spec, err := row.JobSpec()
	if err != nil || spec.Transcode == nil {
		return events.TranscodeVerified{}, nil, errors.Join(err, fmt.Errorf("job %s has no transcode spec", row.ID))
	}
	if result.Verify.SHA256 != row.OutputSHA256 {
		return fail(retryable(ReasonDigestMismatch))
	}

	source, err := s.library.SourceForProcessing(ctx, row.MediaFileID)
	if errors.Is(err, apperr.ErrNotFound) {
		return fail(final(ReasonSourceGone))
	}
	if err != nil {
		return events.TranscodeVerified{}, nil, err
	}
	info, err := s.files.Stat(source.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(final(ReasonSourceMissing))
	}
	if err != nil {
		return events.TranscodeVerified{}, nil, err
	}
	if info.ETag() != row.TransferETag || source.ETag != row.SourceETag {
		return fail(final(ReasonSourceChanged))
	}

	output, err := s.prober.Probe(ctx, row.StagingPath)
	if err != nil {
		if ctx.Err() != nil {
			return events.TranscodeVerified{}, nil, err
		}
		return fail(retryable("ffprobe can't read the output: " + err.Error()))
	}
	video, ok := domain.FirstVideo(output)
	if !ok || video.Codec != spec.Transcode.Codec || video.BitDepth != spec.Transcode.BitDepth {
		return fail(final(fmt.Sprintf("The output is %s %d-bit, not %s %d-bit", video.Codec, video.BitDepth, spec.Transcode.Codec, spec.Transcode.BitDepth)))
	}
	outputEnd, err := s.prober.VideoEnd(ctx, row.StagingPath)
	if err != nil {
		if ctx.Err() != nil {
			return events.TranscodeVerified{}, nil, err
		}
		return fail(retryable("ffprobe can't read the output: " + err.Error()))
	}
	sourceEnd, err := s.prober.VideoEnd(ctx, source.Path)
	if err != nil {
		if ctx.Err() != nil {
			return events.TranscodeVerified{}, nil, err
		}
		return fail(retryable("ffprobe can't read the source: " + err.Error()))
	}
	if delta := outputEnd - sourceEnd; delta.Abs() > maxDurationDelta {
		return fail(retryable(fmt.Sprintf("The output runs %.1f s off the source", delta.Seconds())))
	}

	return events.TranscodeVerified{
		Job:        row.ID,
		MediaFile:  row.MediaFileID,
		StagedPath: row.StagingPath,
		SHA256:     row.OutputSHA256,
		SourceETag: row.SourceETag,
		Stats: events.TranscodeStats{
			OldSize:      row.SourceSize,
			NewSize:      row.OutputSize,
			VideoCodec:   video.Codec,
			BitDepth:     video.BitDepth,
			VMAFMean:     result.Verify.VMAFMean,
			DurationSec:  output.Duration.Std().Seconds(),
			Agent:        agentOf(row),
			Encoder:      spec.Transcode.Encoder,
			DroppedAudio: dropped(streamsOf(source.MediaInfo, domain.StreamAudio), spec.Transcode.KeepAudio),
			DroppedSubs:  dropped(streamsOf(source.MediaInfo, domain.StreamSubtitle), spec.Transcode.KeepSubs),
		},
	}, nil, nil
}

func agentOf(row models.JobRow) domain.AgentID {
	if row.AgentID == nil {
		return ""
	}
	return *row.AgentID
}

func dropped(all, kept []int) []int {
	return slices.DeleteFunc(slices.Clone(all), func(i int) bool { return slices.Contains(kept, i) })
}
