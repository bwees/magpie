package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"

	"magpie/agent/encode"
	"magpie/agent/transfer"
	"magpie/agent/whisper"
	"magpie/internal/agentproto"
)

// run takes one job from fetch to result. A job the server cancelled, or that is no longer leased,
// ends without a result; one cut short by the agent stopping keeps its scratch for a resume.
func (m *Manager) run(ctx context.Context, j *job, device agentproto.DeviceReport, mode agentproto.Mode) {
	result, err := m.process(ctx, j, device, mode)
	j.mu.Lock()
	dropped := j.dropped
	j.mu.Unlock()
	switch {
	case dropped || errors.Is(err, transfer.ErrNotLeased):
		slog.InfoContext(ctx, "agent: job dropped", "job", j.spec.Job)
		m.abandon(j, false)
	case ctx.Err() != nil:
		m.abandon(j, true)
	case err != nil:
		result = agentproto.JobResult{
			Job: j.spec.Job, Outcome: agentproto.OutcomeFailed, Error: err.Error(), Crashed: errors.Is(err, encode.ErrCrashed),
		}
		if errors.Is(err, transfer.ErrSourceChanged) {
			result.Error = agentproto.ErrorSourceChanged
		}
		m.finish(ctx, j, result)
	default:
		m.finish(ctx, j, result)
	}
}

func (m *Manager) process(ctx context.Context, j *job, device agentproto.DeviceReport, mode agentproto.Mode) (agentproto.JobResult, error) {
	if err := prepare(j); err != nil {
		return agentproto.JobResult{}, err
	}
	input, err := m.fetch(ctx, j, mode)
	if err != nil {
		return agentproto.JobResult{}, err
	}
	select {
	case <-ctx.Done():
		return agentproto.JobResult{}, ctx.Err()
	case <-j.started:
	}

	j.set(agentproto.StageEncoding, 0, 0, 0)
	source, err := m.opts.Encoder.Probe(ctx, input)
	if err != nil {
		return agentproto.JobResult{}, err
	}
	if j.spec.Kind == agentproto.KindWhisper {
		return m.transcribe(ctx, j, device, input, source)
	}
	output := filepath.Join(j.dir, outputName)
	work := encode.Job{
		Spec: j.spec, Device: device, Input: input, Source: source, Output: output,
	}
	report, err := m.produce(ctx, j, work)
	if err != nil {
		return agentproto.JobResult{}, err
	}
	result := agentproto.JobResult{Job: j.spec.Job, Verify: report}
	if bad := failedCheck(report); bad != "" {
		slog.WarnContext(ctx, "agent: output failed its checks", "job", j.spec.Job, "check", bad, "encoder", j.spec.Transcode.Encoder)
		result.Outcome, result.Error = agentproto.OutcomeFailed, agentproto.ErrorVerifyFailed
		return result, nil
	}
	if saving := savingPct(report.OutputSize, j.spec.Source.Size); saving < float64(j.spec.Transcode.MinSavingPct) {
		result.Outcome = agentproto.OutcomeNotWorthIt
		result.Error = fmt.Sprintf("The output is only %.0f%% smaller", saving)
		return result, nil
	}

	j.set(agentproto.StageUploading, 0, 0, 0)
	if _, err := m.opts.Transfers.Upload(ctx, j.spec.OutputURL, output, j.transferred(agentproto.StageUploading)); err != nil {
		return agentproto.JobResult{}, err
	}
	result.Outcome = agentproto.OutcomeUploaded
	return result, nil
}

// produce encodes the job and checks the output. When the GPU decoded the source and either step went
// wrong, the CPU decodes it once more: a driver can choke on one file, or drop its frames without an error.
func (m *Manager) produce(ctx context.Context, j *job, work encode.Job) (agentproto.VerifyReport, error) {
	hardware := encode.HardwareDecode(work)
	report, err := m.encodeAndCheck(ctx, j, work, hardware)
	if hardware && ctx.Err() == nil && (err != nil || failedCheck(report) != "") {
		slog.WarnContext(ctx, "agent: trying again with the CPU decoding", "job", j.spec.Job, "check", failedCheck(report), "error", err)
		var cpuErr error
		if report, cpuErr = m.encodeAndCheck(ctx, j, work, false); cpuErr == nil {
			return report, nil
		}
		err = errors.Join(err, cpuErr)
	}
	if check := failedCheck(report); err == nil && check != "" {
		if broken := m.blame(ctx, j, errors.New("the output failed its check: "+check)); errors.Is(broken, encode.ErrCrashed) {
			return report, broken
		}
	}
	return report, m.blame(ctx, j, err)
}

// blame marks an error as a crash when the job's device no longer passes its tests.
func (m *Manager) blame(ctx context.Context, j *job, err error) error {
	if err == nil || ctx.Err() != nil || m.opts.DeviceWorks(ctx, j.spec.DeviceID) {
		return err
	}
	return fmt.Errorf("%w: the GPU no longer passes its tests: %w", encode.ErrCrashed, err)
}

func (m *Manager) encodeAndCheck(ctx context.Context, j *job, work encode.Job, hardwareDecode bool) (agentproto.VerifyReport, error) {
	j.set(agentproto.StageEncoding, 0, 0, 0)
	work.Progress = j.realtime(agentproto.StageEncoding, work.Source.Duration)
	if err := m.opts.Encoder.Transcode(ctx, work, hardwareDecode); err != nil {
		return agentproto.VerifyReport{}, err
	}
	j.set(agentproto.StageChecking, 0, 0, 0)
	work.Progress = j.realtime(agentproto.StageChecking, work.Source.Duration)
	return m.check(ctx, work)
}

// transcribe writes the source's subtitle with Whisper and uploads it. The server checks the SRT itself;
// the report carries only its size and digest.
func (m *Manager) transcribe(ctx context.Context, j *job, device agentproto.DeviceReport, input encode.Input, source encode.Media) (agentproto.JobResult, error) {
	output := filepath.Join(j.dir, subtitleName)
	work := whisper.Job{
		Params: *j.spec.Whisper, Device: device, Input: input, Duration: source.Duration, Dir: j.dir, Output: output,
		Progress: func(fraction float64) { j.set(agentproto.StageEncoding, fraction, 0, 0) },
	}
	if err := m.opts.Whisper.Transcribe(ctx, work); err != nil {
		return agentproto.JobResult{}, m.blame(ctx, j, err)
	}
	var report agentproto.VerifyReport
	info, err := os.Stat(output)
	if err != nil {
		return agentproto.JobResult{}, err
	}
	report.OutputSize = info.Size()
	if report.SHA256, err = transfer.Digest(output); err != nil {
		return agentproto.JobResult{}, err
	}
	j.set(agentproto.StageUploading, 0, 0, 0)
	if _, err := m.opts.Transfers.Upload(ctx, j.spec.OutputURL, output, j.transferred(agentproto.StageUploading)); err != nil {
		return agentproto.JobResult{}, err
	}
	return agentproto.JobResult{Job: j.spec.Job, Outcome: agentproto.OutcomeUploaded, Verify: report}, nil
}

// fetch downloads the source, or in direct-read mode takes the server's transfer slot and hands ffmpeg
// the URL.
func (m *Manager) fetch(ctx context.Context, j *job, mode agentproto.Mode) (encode.Input, error) {
	if mode == agentproto.ModeDirectRead {
		if err := m.opts.Transfers.Reserve(ctx, j.spec.Source); err != nil {
			return encode.Input{}, err
		}
		return m.opts.DirectRead(j.spec.Source), nil
	}
	path := filepath.Join(j.dir, sourceName)
	if err := m.opts.Transfers.Download(ctx, j.spec.Source, path, j.transferred(agentproto.StageFetching)); err != nil {
		return encode.Input{}, err
	}
	j.set(agentproto.StageFetching, 1, 0, 0)
	return encode.Input{Path: path}, nil
}

// check runs the encoder's checks and adds the output's size and digest.
func (m *Manager) check(ctx context.Context, work encode.Job) (agentproto.VerifyReport, error) {
	report, err := m.opts.Encoder.Verify(ctx, work)
	if err != nil {
		return report, err
	}
	info, err := os.Stat(work.Output)
	if err != nil {
		return report, err
	}
	report.OutputSize = info.Size()
	report.SHA256, err = transfer.Digest(work.Output)
	return report, err
}

// failedCheck names the first check the output failed, or "" when it passed them all.
func failedCheck(r agentproto.VerifyReport) string {
	switch {
	case !r.DecodeOK:
		return "decode"
	case !r.StreamMapOK:
		return "stream map"
	case !r.CopiedStreamsOK:
		return "copied streams"
	case r.HDR10Kept != nil && !*r.HDR10Kept:
		return "HDR10 metadata"
	case math.Abs(r.DurationDelta) > agentproto.MaxDurationDelta:
		return "duration"
	case math.Abs(r.SyncDelta) > agentproto.MaxSyncDelta:
		return "audio sync"
	case r.FrameDelta < -agentproto.MaxMissingFrames:
		return "missing frames"
	}
	return ""
}

func savingPct(output, source int64) float64 {
	if source <= 0 {
		return 0
	}
	return (1 - float64(output)/float64(source)) * percent
}
