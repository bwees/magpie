package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// episodeSet holds the episodes an import's videos cover together.
type episodeSet map[domain.EpisodeID]bool

func coveredBy(videos []plannedVideo) episodeSet {
	covered := episodeSet{}
	for _, v := range videos {
		for _, ref := range v.episodes {
			covered[ref.Episode] = true
		}
	}
	return covered
}

func (c episodeSet) sharesAny(f domain.MediaFile) bool {
	return slices.ContainsFunc(f.Episodes, func(ref domain.EpisodeRef) bool { return c[ref.Episode] })
}

func (c episodeSet) coversAll(f domain.MediaFile) bool {
	return !slices.ContainsFunc(f.Episodes, func(ref domain.EpisodeRef) bool { return !c[ref.Episode] })
}

// replacedBy are the files a new video takes the place of: for a movie every file of the title, for a
// series every file sharing an episode with it whose episodes the import covers in full.
func replacedBy(existing []domain.MediaFile, kind domain.MediaKind, video plannedVideo, covered episodeSet) []domain.MediaFile {
	if kind != domain.MediaKindSeries {
		return slices.Clone(existing)
	}
	own := coveredBy([]plannedVideo{video})
	return slices.DeleteFunc(slices.Clone(existing), func(f domain.MediaFile) bool {
		return !own.sharesAny(f) || !covered.coversAll(f)
	})
}

const splitReason = "Would split the multi-episode file %s"

// refuseSplits stops a series import that would replace only some episodes of an existing file, so
// none of that file's episodes goes missing.
func (s *LibraryService) refuseSplits(ctx context.Context, plan importPlan) error {
	if plan.title.Kind != domain.MediaKindSeries {
		return nil
	}
	existing, err := s.library.FilesForTitle(ctx, plan.title.ID)
	if err != nil {
		return err
	}
	covered := coveredBy(plan.videos)
	for _, f := range existing {
		if covered.sharesAny(f) && !covered.coversAll(f) {
			return manual(fmt.Sprintf(splitReason, filepath.Base(f.Path)), plan.files)
		}
	}
	return nil
}

// forget deletes the records of files and returns a FileDeleted for each, the one signal other contexts clean up
// on. A record already gone has none.
func (s *LibraryService) forget(ctx context.Context, files []domain.MediaFile, reason events.DeleteReason) ([]domain.Message, error) {
	var messages []domain.Message
	for _, f := range files {
		deleted, err := s.library.DeleteMediaFile(ctx, f.ID)
		if err != nil {
			return nil, err
		}
		if deleted {
			messages = append(messages, events.FileDeleted{MediaFile: f.ID, Title: f.Title, Episodes: f.Episodes, Path: f.Path, Reason: reason})
		}
	}
	return messages, nil
}

// forgetFile is forget for one file, in its own transaction.
func (s *LibraryService) forgetFile(ctx context.Context, f domain.MediaFile, reason events.DeleteReason) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		events, err := s.forget(ctx, []domain.MediaFile{f}, reason)
		if err != nil {
			return err
		}
		return s.publish(ctx, events...)
	})
}

// removeFiles deletes files from disk. A file already gone counts as removed.
func (s *LibraryService) removeFiles(paths []string) error {
	var errs []error
	for _, path := range paths {
		if err := s.files.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// retireReplaced removes the files an upgrade replaced. They are no longer in the library, so a failure
// only leaves a stray file behind.
func (s *LibraryService) retireReplaced(ctx context.Context, paths []string) {
	if err := s.removeFiles(paths); err != nil {
		slog.WarnContext(ctx, "library: couldn't remove a replaced file", "error", err)
	}
}
