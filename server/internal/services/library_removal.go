package services

import (
	"context"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// DeleteFile removes a file from disk, then its record, and publishes FileDeleted{REMOVED}. A file
// already gone from disk counts as deleted.
func (s *LibraryService) DeleteFile(ctx context.Context, id domain.MediaFileID) error {
	return s.DeleteFiles(ctx, []domain.MediaFileID{id})
}

// removeTitle forgets every file of a removed title, publishing FileDeleted{TITLE_REMOVED} for each, and
// deletes them from disk first when DeleteFiles is set. A rerun picks up the files still recorded.
func (s *LibraryService) removeTitle(ctx context.Context, job RemoveTitleFiles) error {
	files, err := s.library.FilesForTitle(ctx, job.Title)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if job.DeleteFiles {
			if err := s.removeFiles([]string{f.Path}); err != nil {
				return err
			}
		}
		if err := s.forgetFile(ctx, f, events.DeleteTitleRemoved); err != nil {
			return err
		}
		paths = append(paths, f.Path)
	}
	if job.DeleteFiles {
		s.refreshFolders(ctx, paths)
	}
	return nil
}
