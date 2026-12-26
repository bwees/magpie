package services

import (
	"context"
	"errors"
	"io/fs"
	"slices"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// maxWhisperAttempts is how many Whisper jobs one track asks for before it stays MISSING.
const maxWhisperAttempts = 3

// wantsWhisper: Whisper writes the regular track of the title's original language when nothing else
// was found, as long as its earlier attempts haven't run out.
func wantsWhisper(cfg SubtitleSettings, row models.WantedRow, original domain.Language) bool {
	return cfg.WhisperEnabled && !row.Forced && row.Language == original && row.WhisperAttempts < maxWhisperAttempts
}

// requestWhisper asks Transcode for a Whisper job and waits for its reply.
func (s *SubtitleService) requestWhisper(ctx context.Context, row models.WantedRow, cfg SubtitleSettings) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row.Status, row.NextAttemptAt, row.Candidate = domain.WantedStatusWaitingWhisper, nil, nil
		row.WhisperAttempts++
		if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row}); err != nil {
			return err
		}
		run := events.RunAgentJob{
			Kind: domain.JobKindWhisper, MediaFile: row.MediaFileID, Language: row.Language, Model: string(cfg.WhisperModel),
		}
		return s.settle(ctx, row.MediaFileID, run)
	})
}

// storeWhisper moves the staged subtitle to the track's sidecar path, unsynced. A second run of
// the job changes nothing; a result nobody waits for any more, because the track was found meanwhile or the file is
// gone, is dropped. The video's path is read now, so a rename that ran while Whisper worked is followed.
func (s *SubtitleService) storeWhisper(ctx context.Context, e StoreWhisper) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		st, known, err := repositories.LoadState(s.db.Conn(ctx), e.MediaFile)
		if err != nil {
			return err
		}
		if known && slices.ContainsFunc(st.Subtitles, func(sub models.SubtitleRow) bool { return sub.JobID != nil && *sub.JobID == e.Job }) {
			return nil
		}
		file, err := s.library.File(ctx, e.MediaFile)
		if errors.Is(err, apperr.ErrNotFound) {
			return s.sidecars.Remove(e.StagedPath)
		}
		if err != nil {
			return err
		}
		i := slices.IndexFunc(st.Wanted, func(r models.WantedRow) bool { return r.Language == e.Language && !r.Forced })
		if !known || i < 0 || st.Wanted[i].Status == domain.WantedStatusSatisfied {
			return s.sidecars.Remove(e.StagedPath)
		}
		path := subtitleSidecarPath(file.Path, e.Language, false, false)
		err = s.sidecars.Move(e.StagedPath, path)
		if errors.Is(err, fs.ErrNotExist) {
			return s.markWhisperFailed(ctx, e.MediaFile, e.Language)
		}
		if err != nil {
			return err
		}
		job := e.Job
		sub := models.SubtitleRow{
			ID: NewSubtitleID(), MediaFileID: e.MediaFile, Language: e.Language, Source: domain.SourceWhisper,
			Path: path, AddedAt: s.clock.Now(), JobID: &job,
		}
		return s.keep(ctx, st, sub, func() error { return nil })
	})
}

func (s *SubtitleService) whisperFailed(ctx context.Context, e events.JobFailed) error {
	if e.Kind != domain.JobKindWhisper || !e.Final {
		return nil
	}
	return s.markWhisperFailed(ctx, e.MediaFile, e.Language)
}

// markWhisperFailed marks a track that waited for Whisper MISSING. The sweep searches it again and may ask
// Whisper once more. SubtitleMissing goes out the first time Whisper fails it.
func (s *SubtitleService) markWhisperFailed(ctx context.Context, file domain.MediaFileID, language domain.Language) error {
	rows, err := repositories.WantedOf(s.db.Conn(ctx), file)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(rows, func(r models.WantedRow) bool { return r.Language == language && !r.Forced })
	if i < 0 || rows[i].Status != domain.WantedStatusWaitingWhisper {
		return nil
	}
	row := rows[i]
	cfg, err := SubtitleSettingsKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	next := nextMissingAttempt(cfg, row.CreatedAt, now)
	failedBefore := row.Reason == events.MissingWhisperFailed
	row.Status, row.Reason, row.NextAttemptAt = domain.WantedStatusMissing, events.MissingWhisperFailed, &next
	if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row}); err != nil {
		return err
	}
	if failedBefore {
		return s.settle(ctx, file)
	}
	return s.settle(ctx, file, events.SubtitleMissing{MediaFile: file, Language: language, Reason: events.MissingWhisperFailed})
}
