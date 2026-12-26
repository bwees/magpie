package services

import (
	"context"
	"errors"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// undetermined is ffprobe's tag for a stream without a language.
const undetermined domain.Language = "und"

// recompute works through files in batches of this size after a wanted-language change.
const recomputeBatch = 100

func NewSubtitleID() domain.SubtitleID { return domain.NewID[domain.SubtitleID]() }

// embeddedRows are the subtitle tracks inside the video. Image tracks count; untagged ones can't satisfy a language.
func embeddedRows(file domain.MediaFileID, info domain.MediaInfo, now time.Time) []models.SubtitleRow {
	var rows []models.SubtitleRow
	for _, stream := range info.Streams {
		if stream.Kind != domain.StreamSubtitle || stream.Language == "" || stream.Language == undetermined {
			continue
		}
		index := stream.Index
		rows = append(rows, models.SubtitleRow{
			ID: NewSubtitleID(), MediaFileID: file, Language: stream.Language, Forced: stream.Forced,
			Source: domain.SourceEmbedded, StreamIndex: &index, AddedAt: now,
		})
	}
	return rows
}

// wantedList reads a title's effective wanted languages. A title Catalog no longer knows wants nothing.
func (s *SubtitleService) wantedList(ctx context.Context, title domain.TitleID) ([]domain.WantedLanguage, error) {
	list, err := s.catalog.WantedLanguages(ctx, title)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	return list, err
}

// recordImport stores a new file's embedded tracks and release sidecars and opens a wanted row for every
// wanted track. Replaces is ignored: the old file is cleaned up on its FileDeleted. The file starts unsettled,
// so one the import already covers settles at once.
func (s *SubtitleService) recordImport(ctx context.Context, e events.FileImported) error {
	list, err := s.wantedList(ctx, e.Title)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	file := models.FileRow{MediaFileID: e.MediaFile, TitleID: e.Title, EpisodeIDs: subtitleEpisodeIDs(e.Episodes), ImportedAt: now}
	if err := repositories.InsertFile(s.db.Conn(ctx), file); err != nil {
		return err
	}
	subs := embeddedRows(e.MediaFile, e.MediaInfo, now)
	for _, sc := range e.Sidecars {
		subs = append(subs, models.SubtitleRow{
			ID: NewSubtitleID(), MediaFileID: e.MediaFile, Language: sc.Language, Forced: sc.Forced, SDH: sc.SDH,
			Source: domain.SourceRelease, Path: sc.Path, AddedAt: now,
		})
	}
	for _, sub := range subs {
		if err := repositories.SaveSubtitle(s.db.Conn(ctx), sub); err != nil {
			return err
		}
	}
	return s.applyWanted(ctx, e.MediaFile, nil, list, subs, domain.PriorityImport)
}

// applyWanted saves the reconciled wanted rows, books a search when a track is open, and settles the file.
func (s *SubtitleService) applyWanted(ctx context.Context, file domain.MediaFileID, existing []models.WantedRow, list []domain.WantedLanguage, subs []models.SubtitleRow, priority domain.WantedPriority) error {
	keep, drop := reconcile(file, existing, list, subs, priority, s.clock.Now())
	if err := repositories.DeleteWanted(s.db.Conn(ctx), drop); err != nil {
		return err
	}
	if err := repositories.SaveWanted(s.db.Conn(ctx), keep); err != nil {
		return err
	}
	if hasOpenTrack(keep) {
		if err := s.jobs.Enqueue(ctx, SearchFile{MediaFile: file, Priority: priority}); err != nil {
			return err
		}
	}
	return s.settle(ctx, file)
}

// recordTranscode re-reads the embedded tracks after a transcode, which may have dropped some.
func (s *SubtitleService) recordTranscode(ctx context.Context, e events.FileTranscoded) error {
	st, known, err := repositories.LoadState(s.db.Conn(ctx), e.MediaFile)
	if err != nil || !known {
		return err
	}
	file, err := s.library.File(ctx, e.MediaFile)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	list, err := s.wantedList(ctx, st.File.TitleID)
	if err != nil {
		return err
	}
	var stale []domain.SubtitleID
	var subs []models.SubtitleRow
	for _, sub := range st.Subtitles {
		if sub.Source == domain.SourceEmbedded {
			stale = append(stale, sub.ID)
		} else {
			subs = append(subs, sub)
		}
	}
	if err := repositories.DeleteSubtitles(s.db.Conn(ctx), stale); err != nil {
		return err
	}
	embedded := embeddedRows(e.MediaFile, file.MediaInfo, s.clock.Now())
	for _, sub := range embedded {
		if err := repositories.SaveSubtitle(s.db.Conn(ctx), sub); err != nil {
			return err
		}
	}
	return s.applyWanted(ctx, e.MediaFile, st.Wanted, list, append(subs, embedded...), domain.PriorityImport)
}

// forgetFile drops a deleted file's rows and books the removal of its sidecars. A file that Library only
// stopped tracking keeps its sidecars on disk.
func (s *SubtitleService) forgetFile(ctx context.Context, e events.FileDeleted) error {
	paths, err := repositories.DeleteFile(s.db.Conn(ctx), e.MediaFile)
	if err != nil || len(paths) == 0 || e.Reason == events.DeleteRootFolderRemoved {
		return err
	}
	return s.jobs.Enqueue(ctx, RemoveSidecars{Paths: paths})
}

// followRename points the file's stored sidecars at the paths Library moved them to.
func (s *SubtitleService) followRename(ctx context.Context, e events.FileRenamed) error {
	if err := repositories.SetFileEpisodes(s.db.Conn(ctx), e.MediaFile, subtitleEpisodeIDs(e.Episodes)); err != nil {
		return err
	}
	return repositories.MoveSidecars(s.db.Conn(ctx), e.MediaFile, e.Sidecars)
}

func subtitleEpisodeIDs(refs []domain.EpisodeRef) []domain.EpisodeID {
	ids := make([]domain.EpisodeID, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.Episode)
	}
	return ids
}

// rerun drops a file's provider and Whisper subtitles, blocklists the provider's files for it and searches again.
func (s *SubtitleService) rerun(ctx context.Context, e events.IssueActionRequested) error {
	if e.Action != events.IssueActionRerunSubtitles {
		return nil
	}
	files, err := s.issueFiles(ctx, e)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := s.rerunFile(ctx, file); err != nil {
			return err
		}
	}
	return nil
}

func (s *SubtitleService) issueFiles(ctx context.Context, e events.IssueActionRequested) ([]domain.MediaFileID, error) {
	if e.Episode != nil {
		file, err := s.library.FileForEpisode(ctx, *e.Episode)
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, nil
		}
		return []domain.MediaFileID{file.ID}, err
	}
	files, err := s.library.FilesForTitle(ctx, e.Title)
	ids := make([]domain.MediaFileID, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	return ids, err
}

func (s *SubtitleService) rerunFile(ctx context.Context, file domain.MediaFileID) error {
	st, known, err := repositories.LoadState(s.db.Conn(ctx), file)
	if err != nil || !known {
		return err
	}
	list, err := s.wantedList(ctx, st.File.TitleID)
	if err != nil {
		return err
	}
	var dropped []domain.SubtitleID
	var paths []string
	var kept []models.SubtitleRow
	for _, sub := range st.Subtitles {
		if sub.Source != domain.SourceProvider && sub.Source != domain.SourceWhisper {
			kept = append(kept, sub)
			continue
		}
		dropped = append(dropped, sub.ID)
		paths = append(paths, sub.Path)
		if sub.ProviderFileID != nil {
			if err := repositories.Block(s.db.Conn(ctx), file, *sub.ProviderFileID); err != nil {
				return err
			}
		}
	}
	if err := repositories.DeleteSubtitles(s.db.Conn(ctx), dropped); err != nil {
		return err
	}
	if len(paths) > 0 {
		if err := s.jobs.Enqueue(ctx, RemoveSidecars{Paths: paths}); err != nil {
			return err
		}
	}
	return s.applyWanted(ctx, file, st.Wanted, list, kept, domain.PriorityManual)
}

// recompute brings one batch of files in line with their current wanted languages and books the next batch.
func (s *SubtitleService) recompute(ctx context.Context, job RecomputeWanted) error {
	files, err := repositories.FilesAfter(s.db.Conn(ctx), job.Title, job.After, recomputeBatch)
	if err != nil {
		return err
	}
	lists := map[domain.TitleID][]domain.WantedLanguage{}
	for _, f := range files {
		list, cached := lists[f.TitleID]
		if !cached {
			if list, err = s.wantedList(ctx, f.TitleID); err != nil {
				return err
			}
			lists[f.TitleID] = list
		}
		if err := s.recomputeFile(ctx, f.MediaFileID, list); err != nil {
			return err
		}
	}
	if len(files) < recomputeBatch {
		return nil
	}
	return s.jobs.Enqueue(ctx, RecomputeWanted{Title: job.Title, After: files[len(files)-1].MediaFileID})
}

func (s *SubtitleService) recomputeFile(ctx context.Context, file domain.MediaFileID, list []domain.WantedLanguage) error {
	unlock := s.lockFile(file)
	defer unlock()
	return s.db.Write(ctx, func(ctx context.Context) error {
		st, known, err := repositories.LoadState(s.db.Conn(ctx), file)
		if err != nil || !known {
			return err
		}
		return s.applyWanted(ctx, file, st.Wanted, list, st.Subtitles, domain.PriorityBacklog)
	})
}

// removeSidecars deletes sidecar files no stored subtitle points at any more. The check and the removal
// share a write transaction, so a subtitle written to the same path meanwhile keeps its file.
func (s *SubtitleService) removeSidecars(ctx context.Context, job RemoveSidecars) error {
	for _, path := range job.Paths {
		err := s.db.Write(ctx, func(ctx context.Context) error {
			used, err := repositories.PathInUse(s.db.Conn(ctx), path)
			if err != nil || used {
				return err
			}
			return s.sidecars.Remove(path)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
