package services

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"gorm.io/gorm"
)

const (
	// transcodedExtension is the container every transcode produces.
	transcodedExtension = ".mkv"
)

// swapRejection stops a swap: the staged file is dropped and Transcode is told why.
type swapRejection struct {
	reason events.SwapRejectReason
	detail string
}

func (r *swapRejection) Error() string { return string(r.reason) + ": " + r.detail }

func reject(reason events.SwapRejectReason, detail string) error {
	return &swapRejection{reason: reason, detail: detail}
}

// swap replaces a media file with its verified transcode. The file must be the one the job leased, the
// staged file must be the upload Transcode checked, and ffprobe must agree it is the same video. The
// rename is atomic; the old file goes only if the extension changed.
func (s *LibraryService) swap(ctx context.Context, job SwapTranscode) error {
	v := job.Verified
	file, err := s.library.FileRow(ctx, v.MediaFile)
	if errors.Is(err, repositories.ErrFileNotFound) {
		return s.rejectSwap(ctx, v, &swapRejection{reason: events.SwapFileGone, detail: "the media file is no longer in the library"})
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
func (s *LibraryService) checkSwap(ctx context.Context, file domain.StoredFile, v events.TranscodeVerified) (string, domain.MediaInfo, error) {
	fail := func(err error) (string, domain.MediaInfo, error) { return "", domain.MediaInfo{}, err }
	info, err := s.files.Stat(file.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(reject(events.SwapFileGone, "the media file is gone from disk"))
	}
	if err != nil {
		return fail(err)
	}
	if file.ETag != v.SourceETag || etagOf(info) != v.SourceETag {
		return fail(reject(events.SwapSourceChanged, "the file changed after the transcode started"))
	}
	if filepath.Dir(v.StagedPath) != filepath.Join(file.RootFolder, repositories.StagingDirName) {
		return fail(reject(events.SwapHashMismatch, "the staged file isn't in the file's staging folder"))
	}
	sum, err := s.hasher.SHA256(v.StagedPath)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(reject(events.SwapHashMismatch, "the staged file is missing"))
	}
	if err != nil {
		return fail(err)
	}
	if sum != v.SHA256 {
		return fail(reject(events.SwapHashMismatch, "the staged file isn't the verified upload"))
	}
	staged, err := s.prober.Probe(ctx, v.StagedPath)
	if errors.Is(err, clients.ErrProbeFailed) {
		return fail(reject(events.SwapProbeFailed, err.Error()))
	}
	if err != nil {
		return fail(err)
	}
	if !keptStreams(file.MediaInfo, staged, v.Stats) {
		return fail(reject(events.SwapProbeFailed, "the transcode doesn't have the streams the job kept"))
	}
	return strings.TrimSuffix(file.Path, filepath.Ext(file.Path)) + transcodedExtension, staged, nil
}

// keptStreams leaves extra video streams out: the encode keeps one, and drops cover art.
func keptStreams(source, staged domain.MediaInfo, stats events.TranscodeStats) bool {
	have, had := streamCounts(staged), streamCounts(source)
	return have[domain.StreamVideo] > 0 &&
		have[domain.StreamAudio] == had[domain.StreamAudio]-len(stats.DroppedAudio) &&
		have[domain.StreamSubtitle] == had[domain.StreamSubtitle]-len(stats.DroppedSubs)
}

func streamCounts(info domain.MediaInfo) map[domain.StreamKind]int {
	counts := map[domain.StreamKind]int{}
	for _, s := range info.Streams {
		counts[s.Kind]++
	}
	return counts
}

func (s *LibraryService) rejectSwap(ctx context.Context, v events.TranscodeVerified, rejection *swapRejection) error {
	slog.WarnContext(ctx, "library: rejecting a transcode", "file", v.MediaFile, "job", v.Job, "reason", rejection.reason, "detail", rejection.detail)
	if err := s.files.Remove(v.StagedPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		rejected := events.TranscodeSwapRejected{Job: v.Job, MediaFile: v.MediaFile, Reason: rejection.reason, Detail: rejection.detail}
		return s.publish(ctx, rejected)
	})
}

func (s *LibraryService) commitSwap(ctx context.Context, file domain.StoredFile, final string, media domain.MediaInfo) error {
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
		err := s.db.Conn(ctx).Model(&models.MediaFileRow{}).Where("id = ?", file.ID).Updates(map[string]any{
			"path": final, "size": info.Size, "media_info": string(encoded), "etag": etagOf(info),
			"transcoded": true, "transcoded_at": now, "original_size": gorm.Expr("COALESCE(original_size, ?)", file.Size),
		}).Error
		if err != nil {
			return err
		}
		transcoded := events.FileTranscoded{MediaFile: file.ID, Path: final, OldSize: file.Size, NewSize: info.Size}
		return s.publish(ctx, transcoded)
	})
}
