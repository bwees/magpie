package services

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"magpie/internal/domain"
)

// restampETags gives each file without an ETag the one its file on disk has now. A file gone from disk
// keeps none, so a swap of it is rejected.
func (s *LibraryService) restampETags(ctx context.Context, _ RestampETags) error {
	files, err := s.library.UnstampedFiles(ctx)
	if err != nil || len(files) == 0 {
		return err
	}
	etags := make(map[domain.MediaFileID]string, len(files))
	for _, f := range files {
		info, err := s.files.Stat(f.Path)
		if errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "library: a file to restamp is gone from disk", "path", f.Path)
			continue
		}
		if err != nil {
			return err
		}
		etags[f.ID] = etagOf(info)
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		for id, etag := range etags {
			if err := s.library.StampFile(ctx, id, etag); err != nil {
				return err
			}
		}
		return nil
	})
}
