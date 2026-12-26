package library

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/library/api"
)

// refreshFolders asks Jellyfin to rescan each folder once. A failure is only logged; the files count as
// available either way.
func (s *Service) refreshFolders(ctx context.Context, files []string) {
	folders := make([]string, 0, len(files))
	for _, f := range files {
		folders = append(folders, filepath.Dir(f))
	}
	for _, folder := range slices.Compact(slices.Sorted(slices.Values(folders))) {
		if err := s.jellyfin.RefreshPath(ctx, folder); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.WarnContext(ctx, "library: Jellyfin refresh failed", "folder", folder, "error", err)
		}
	}
}

// importedEvents are a new file's FileImported and its ItemAvailable: a file counts as available once it is in
// the library.
func importedEvents(imported api.FileImported) []domain.Message {
	episodes := make([]domain.EpisodeID, 0, len(imported.Episodes))
	for _, ref := range imported.Episodes {
		episodes = append(episodes, ref.Episode)
	}
	return []domain.Message{imported, api.ItemAvailable{Title: imported.Title, Episodes: episodes}}
}
