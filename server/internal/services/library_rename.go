package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

const (
	renameTempPrefix = ".magpie-rename-"
	sidecarJoin      = "."
	pathSeparator    = "/"
)

var errTargetExists = errors.New("library: another file already has that name")

// fileMove renames a video, and every file sharing its basename, to a new video path.
type fileMove struct {
	from, to string
}

// pathMove is one file of a fileMove with the temporary name it passes through.
type pathMove struct {
	from, to, temp string
}

// moveResult is how one fileMove went: the sidecars that moved with the video, or why nothing moved.
type moveResult struct {
	sidecars []events.SidecarMove
	err      error
}

// sidecarMoves lists the sidecars of a moved video; the video itself comes first in paths.
func sidecarMoves(paths []pathMove) []events.SidecarMove {
	moves := []events.SidecarMove{}
	for _, p := range paths[1:] {
		moves = append(moves, events.SidecarMove{OldPath: p.from, NewPath: p.to})
	}
	return moves
}

func stem(path string) string { return strings.TrimSuffix(path, filepath.Ext(path)) }

// pathsOf lists the video and its sidecars with where each goes; a sidecar keeps what follows the video's basename.
func (s *LibraryService) pathsOf(m fileMove) ([]pathMove, error) {
	sidecars, err := s.sidecarsOf(m.from)
	if err != nil {
		return nil, err
	}
	paths := []pathMove{{from: m.from, to: m.to}}
	for _, sidecar := range sidecars {
		paths = append(paths, pathMove{from: sidecar, to: stem(m.to) + strings.TrimPrefix(sidecar, stem(m.from))})
	}
	for i := range paths {
		paths[i].temp = filepath.Join(filepath.Dir(paths[i].to), renameTempPrefix+filepath.Base(paths[i].to))
	}
	return paths, nil
}

// sidecarsOf lists the files beside a video whose names are its basename, a dot and more; other videos are left out.
func (s *LibraryService) sidecarsOf(video string) ([]string, error) {
	dir := filepath.Dir(video)
	prefix := filepath.Base(stem(video)) + sidecarJoin
	var sidecars []string
	err := s.files.Walk(dir, func(path string, info clients.FileInfo) error {
		switch name := filepath.Base(path); {
		case path == dir:
		case info.IsDir():
			return fs.SkipDir
		case path != video && strings.HasPrefix(name, prefix) && fileKind(name) != domain.FileVideo:
			sidecars = append(sidecars, path)
		}
		return nil
	})
	return sidecars, err
}

// moveFiles renames each video with its sidecars and says how each move went. Every file passes through a
// temporary name first, so videos can trade names. A move that fails is put back, and the others go ahead.
func (s *LibraryService) moveFiles(moves []fileMove) []moveResult {
	results := make([]moveResult, len(moves))
	staged := make([][]pathMove, len(moves))
	sources := make(map[string]bool, len(moves))
	for _, m := range moves {
		sources[m.from] = true
	}
	for i, m := range moves {
		switch {
		case m.from == m.to:
			continue
		case !sources[m.to] && s.alreadyMoved(m):
			results[i].sidecars = s.movedSidecars(m)
			continue
		}
		staged[i], results[i].err = s.pathsOf(m)
		if results[i].err == nil {
			results[i].err = s.stage(staged[i])
		}
	}
	for i, paths := range staged {
		if len(paths) == 0 || results[i].err != nil {
			continue
		}
		if results[i].err = s.unstage(paths); results[i].err == nil {
			results[i].sidecars = sidecarMoves(paths)
		}
	}
	return results
}

// movedSidecars finds the sidecars that went with a video an interrupted run already moved.
func (s *LibraryService) movedSidecars(m fileMove) []events.SidecarMove {
	moves := []events.SidecarMove{}
	sidecars, err := s.sidecarsOf(m.to)
	if err != nil {
		slog.Warn("library: couldn't list the sidecars of a renamed file", "path", m.to, "error", err)
		return moves
	}
	for _, sidecar := range sidecars {
		moves = append(moves, events.SidecarMove{OldPath: stem(m.from) + strings.TrimPrefix(sidecar, stem(m.to)), NewPath: sidecar})
	}
	return moves
}

// stage moves every path to its temporary name, or none of them.
func (s *LibraryService) stage(paths []pathMove) error {
	for i, p := range paths {
		err := s.files.MkdirAll(filepath.Dir(p.to))
		if err == nil {
			err = s.files.Rename(p.from, p.temp)
		}
		if err != nil {
			s.putBack(paths[:i], func(p pathMove) string { return p.temp })
			return err
		}
	}
	return nil
}

// unstage gives every path its final name without overwriting another file; if one can't, all go back.
func (s *LibraryService) unstage(paths []pathMove) error {
	for i, p := range paths {
		err := s.vacant(p.to)
		if err == nil {
			err = s.files.Rename(p.temp, p.to)
		}
		if err != nil {
			s.putBack(paths[:i], func(p pathMove) string { return p.to })
			s.putBack(paths[i:], func(p pathMove) string { return p.temp })
			return err
		}
	}
	return nil
}

func (s *LibraryService) vacant(path string) error {
	_, err := s.files.Stat(path)
	switch {
	case err == nil:
		return fmt.Errorf("%w: %s", errTargetExists, path)
	case errors.Is(err, fs.ErrNotExist):
		return nil
	}
	return err
}

func (s *LibraryService) putBack(paths []pathMove, current func(pathMove) string) {
	for _, p := range paths {
		if err := s.files.Rename(current(p), p.from); err != nil {
			slog.Error("library: a file couldn't be put back after a failed rename", "path", current(p), "want", p.from, "error", err)
		}
	}
}

// removeEmptyDirs removes dir and its parents up to, not including, stop, while they are empty.
func (s *LibraryService) removeEmptyDirs(dir, stop string) {
	for ; dir != stop && isWithin(stop, dir); dir = filepath.Dir(dir) {
		if s.files.Remove(dir) != nil {
			return
		}
	}
}

func isWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// renumbered is a media file whose episodes moved, with its new numbers and name.
type renumbered struct {
	file     domain.StoredFile
	episodes []domain.EpisodeRef
	target   string
}

// renameEpisodes renames the files of the episodes an episode-group change moved, with their sidecars, to the
// new numbers. A file that can't be renamed keeps its name and numbers and is flagged.
func (s *LibraryService) renameEpisodes(ctx context.Context, job RenameEpisodes) error {
	changed := job.Change
	if err := ctx.Err(); err != nil {
		return err
	}
	title, err := s.catalog.Title(ctx, changed.Title)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	files, err := s.library.Files(ctx, "title_id = ?", changed.Title)
	if err != nil {
		return err
	}
	moves := map[domain.EpisodeID]events.EpisodeMove{}
	for _, m := range changed.Moves {
		moves[m.Episode] = m
	}
	var plans []renumbered
	for _, f := range files {
		if episodes, moved := libraryRenumber(f.Episodes, moves); moved {
			plans = append(plans, renumbered{file: f, episodes: episodes, target: renamedEpisodePath(f, title, episodes)})
		}
	}
	if len(plans) == 0 {
		return nil
	}
	// Once files have moved, their records must follow even during shutdown.
	results := s.moveFiles(movesOf(plans))
	return s.commitRenames(context.WithoutCancel(ctx), plans, results)
}

// libraryRenumber applies the moves to a file's episodes; moved is false when none of them moved.
func libraryRenumber(episodes []domain.EpisodeRef, moves map[domain.EpisodeID]events.EpisodeMove) (out []domain.EpisodeRef, moved bool) {
	out = slices.Clone(episodes)
	for i, ref := range out {
		m, ok := moves[ref.Episode]
		if ok && ref.Season == m.FromSeason && ref.Number == m.FromNo {
			out[i].Season, out[i].Number = m.ToSeason, m.ToNo
			moved = true
		}
	}
	slices.SortFunc(out, func(a, b domain.EpisodeRef) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	return out, moved
}

// renamedEpisodePath keeps the file in its show's folder under the root and renames it within, by the
// fixed naming. A file lying loose in the root moves into the title's conventional folder.
func renamedEpisodePath(f domain.StoredFile, t domain.Title, episodes []domain.EpisodeRef) string {
	show := titleFolder(f.RootFolder, t)
	if rel, err := filepath.Rel(f.RootFolder, f.Path); err == nil && strings.Contains(filepath.ToSlash(rel), pathSeparator) && !strings.HasPrefix(rel, "..") {
		show = filepath.Join(f.RootFolder, strings.Split(filepath.ToSlash(rel), pathSeparator)[0])
	}
	return filepath.Join(show, episodeInShow(t, episodes, filepath.Ext(f.Path)))
}

func movesOf(plans []renumbered) []fileMove {
	moves := make([]fileMove, len(plans))
	for i, p := range plans {
		moves[i] = fileMove{from: p.file.Path, to: p.target}
	}
	return moves
}

// alreadyMoved recognises a rename an interrupted run already made: the old path is gone and the new one is there.
func (s *LibraryService) alreadyMoved(m fileMove) bool {
	_, fromErr := s.files.Stat(m.from)
	_, toErr := s.files.Stat(m.to)
	return errors.Is(fromErr, fs.ErrNotExist) && toErr == nil
}

// commitRenames records the files that moved, with a FileRenamed for each, and flags the ones that didn't,
// then asks Jellyfin to rescan the folders on both sides.
func (s *LibraryService) commitRenames(ctx context.Context, plans []renumbered, results []moveResult) error {
	var touched []string
	err := s.db.Write(ctx, func(ctx context.Context) error {
		touched = touched[:0]
		var messages []domain.Message
		for i, p := range plans {
			if err := results[i].err; err != nil {
				slog.WarnContext(ctx, "library: a file kept its name after an episode-group change", "path", p.file.Path, "want", p.target, "error", err)
				if err := repositories.FlagRenameProblem(s.db.Conn(ctx), p.file.ID, renameProblem(p.target, err)); err != nil {
					return err
				}
				continue
			}
			etag := p.file.ETag
			if info, err := s.files.Stat(p.target); err == nil {
				etag = etagOf(info)
			}
			if err := repositories.MoveMediaFile(s.db.Conn(ctx), p.file.ID, p.target, etag, p.episodes); err != nil {
				return err
			}
			touched = append(touched, p.file.Path, p.target)
			if p.file.Path == p.target {
				continue
			}
			messages = append(messages, events.FileRenamed{
				MediaFile: p.file.ID, Title: p.file.Title, Episodes: p.episodes,
				OldPath: p.file.Path, NewPath: p.target, Sidecars: results[i].sidecars,
			})
		}
		return s.publish(ctx, messages...)
	})
	if err != nil {
		return err
	}
	for i, p := range plans {
		if results[i].err == nil {
			s.removeEmptyDirs(filepath.Dir(p.file.Path), p.file.RootFolder)
		}
	}
	s.refreshFolders(ctx, touched)
	return nil
}

func renameProblem(target string, err error) string {
	return fmt.Sprintf("Couldn't rename it to %s: %v", filepath.Base(target), err)
}

// RenameProblems are the reasons a title's files kept their old names after a renumbering, by file.
func (s *LibraryService) RenameProblems(ctx context.Context, title domain.TitleID) (map[domain.MediaFileID]string, error) {
	return s.library.RenameProblems(ctx, title)
}
