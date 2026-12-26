package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"gorm.io/gorm"
)

// titleFiles lists a title's files with their episodes, newest first, inside a transaction.
func titleFiles(tx *gorm.DB, title domain.TitleID) ([]domain.MediaFile, error) {
	var rows []models.MediaFileRow
	if err := tx.Where("title_id = ?", title).Order(repositories.NewestFirst).Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]domain.MediaFileID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	var episodes []models.MediaFileEpisodeRow
	if err := tx.Where("media_file_id IN ?", ids).Order(repositories.EpisodeOrder).Find(&episodes).Error; err != nil {
		return nil, err
	}
	files := make([]domain.MediaFile, 0, len(rows))
	for _, row := range rows {
		refs := []domain.EpisodeRef{}
		for _, e := range episodes {
			if e.MediaFileID == row.ID {
				refs = append(refs, domain.EpisodeRef{Episode: e.EpisodeID, Season: e.Season, Number: e.Number})
			}
		}
		files = append(files, domain.MediaFile{ID: row.ID, Title: row.TitleID, Path: row.Path, Episodes: refs})
	}
	return files, nil
}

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

// deleteMediaFile reports false when the record was already gone.
func deleteMediaFile(tx *gorm.DB, id domain.MediaFileID) (bool, error) {
	if err := tx.Where("media_file_id = ?", id).Delete(&models.MediaFileEpisodeRow{}).Error; err != nil {
		return false, err
	}
	deleted := tx.Where("id = ?", id).Delete(&models.MediaFileRow{})
	return deleted.RowsAffected > 0, deleted.Error
}

// forget deletes the records of files and returns a FileDeleted for each, the one signal other contexts clean up
// on. A record already gone has none.
func (s *LibraryService) forget(ctx context.Context, files []domain.MediaFile, reason events.DeleteReason) ([]domain.Message, error) {
	var messages []domain.Message
	for _, f := range files {
		deleted, err := deleteMediaFile(s.db.Conn(ctx), f.ID)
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
