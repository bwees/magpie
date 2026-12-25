package library

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"

	"magpie/internal/library/api"
	transcodeapi "magpie/internal/transcode/api"

	"gorm.io/gorm"
)

const (
	// transcodedExtension is the container every transcode produces.
	transcodedExtension = ".mkv"
)

// swapRejection stops a swap: the staged file is dropped and Transcode is told why.
type swapRejection struct {
	reason api.SwapRejectReason
	detail string
}

func (r *swapRejection) Error() string { return string(r.reason) + ": " + r.detail }

func reject(reason api.SwapRejectReason, detail string) error {
	return &swapRejection{reason: reason, detail: detail}
}

// swap replaces a media file with its verified transcode. The file must be the one the job leased, the
// staged file must be the upload Transcode checked, and ffprobe must agree it is the same video. The
// rename is atomic; the old file goes only if the extension changed.
func (s *Service) swap(ctx context.Context, job SwapTranscode) error {
	v := job.Verified
	file, err := s.repo.file(ctx, v.MediaFile)
	if errors.Is(err, ErrFileNotFound) {
		return s.rejectSwap(ctx, v, &swapRejection{reason: api.SwapFileGone, detail: "the media file is no longer in the library"})
	}
	if err != nil {
		return err
	}
	if _, err := s.files.Stat(v.StagedPath); errors.Is(err, fs.ErrNotExist) && file.Transcoded {
		return nil
	}
	final, media, err := s.checkSwap(ctx, file, v)
	var rejection *swapRejection
	if errors.As(err, &rejection) {
		return s.rejectSwap(ctx, v, rejection)
	}
	if err != nil {
		return err
	}

	if err := s.files.Rename(v.StagedPath, final); err != nil {
		return err
	}
	if final != file.Path {
		if err := s.files.Remove(file.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "library: removing the file a transcode replaced", "path", file.Path, "error", err)
		}
	}
	// The new file is in place by now, so its record must be written even during shutdown.
	if err := s.commitSwap(context.WithoutCancel(ctx), file, final, media); err != nil {
		return err
	}
	s.refreshFolders(ctx, []string{final})
	return nil
}

// checkSwap returns the path the transcode goes to and its media info, or a *swapRejection.
func (s *Service) checkSwap(ctx context.Context, file storedFile, v transcodeapi.TranscodeVerified) (string, api.MediaInfo, error) {
	fail := func(err error) (string, api.MediaInfo, error) { return "", api.MediaInfo{}, err }
	info, err := s.files.Stat(file.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(reject(api.SwapFileGone, "the media file is gone from disk"))
	}
	if err != nil {
		return fail(err)
	}
	if file.ETag != v.SourceETag || etagOf(info) != v.SourceETag {
		return fail(reject(api.SwapSourceChanged, "the file changed after the transcode started"))
	}
	if filepath.Dir(v.StagedPath) != filepath.Join(file.RootFolder, StagingDirName) {
		return fail(reject(api.SwapHashMismatch, "the staged file isn't in the file's staging folder"))
	}
	sum, err := s.hasher.SHA256(v.StagedPath)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(reject(api.SwapHashMismatch, "the staged file is missing"))
	}
	if err != nil {
		return fail(err)
	}
	if sum != v.SHA256 {
		return fail(reject(api.SwapHashMismatch, "the staged file isn't the verified upload"))
	}
	staged, err := s.prober.Probe(ctx, v.StagedPath)
	if errors.Is(err, ErrProbeFailed) {
		return fail(reject(api.SwapProbeFailed, err.Error()))
	}
	if err != nil {
		return fail(err)
	}
	if !keptStreams(file.MediaInfo, staged, v.Stats) {
		return fail(reject(api.SwapProbeFailed, "the transcode doesn't have the streams the job kept"))
	}
	return strings.TrimSuffix(file.Path, filepath.Ext(file.Path)) + transcodedExtension, staged, nil
}

// keptStreams leaves extra video streams out: the encode keeps one, and drops cover art.
func keptStreams(source, staged api.MediaInfo, stats transcodeapi.TranscodeStats) bool {
	have, had := streamCounts(staged), streamCounts(source)
	return have[api.StreamVideo] > 0 &&
		have[api.StreamAudio] == had[api.StreamAudio]-len(stats.DroppedAudio) &&
		have[api.StreamSubtitle] == had[api.StreamSubtitle]-len(stats.DroppedSubs)
}

func streamCounts(info api.MediaInfo) map[api.StreamKind]int {
	counts := map[api.StreamKind]int{}
	for _, s := range info.Streams {
		counts[s.Kind]++
	}
	return counts
}

func (s *Service) rejectSwap(ctx context.Context, v transcodeapi.TranscodeVerified, rejection *swapRejection) error {
	slog.WarnContext(ctx, "library: rejecting a transcode", "file", v.MediaFile, "job", v.Job, "reason", rejection.reason, "detail", rejection.detail)
	if err := s.files.Remove(v.StagedPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		rejected := api.TranscodeSwapRejected{Job: v.Job, MediaFile: v.MediaFile, Reason: rejection.reason, Detail: rejection.detail}
		return s.publish(ctx, rejected)
	})
}

func (s *Service) commitSwap(ctx context.Context, file storedFile, final string, media api.MediaInfo) error {
	info, err := s.files.Stat(final)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(media)
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	return s.db.Write(ctx, func(ctx context.Context) error {
		err := s.db.Conn(ctx).Model(&mediaFileRow{}).Where("id = ?", file.ID).Updates(map[string]any{
			"path": final, "size": info.Size, "media_info": string(encoded), "etag": etagOf(info),
			"transcoded": true, "transcoded_at": now, "original_size": gorm.Expr("COALESCE(original_size, ?)", file.Size),
		}).Error
		if err != nil {
			return err
		}
		transcoded := api.FileTranscoded{MediaFile: file.ID, Path: final, OldSize: file.Size, NewSize: info.Size}
		return s.publish(ctx, transcoded)
	})
}
