package services

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrInvalidRootFolder = apperr.New(apperr.KindInvalid, "invalid_root_folder", "the root folder is not valid")
	ErrRootFolderExists  = apperr.New(apperr.KindConflict, "root_folder_exists", "that folder is already a root folder")
)

// writeProbeName is created and removed in a new root folder to check that Magpie can write there.
const writeProbeName = ".magpie-write-check"

// FolderLink is one root folder's result in the hardlink check, with what the folder holds.
type FolderLink struct {
	domain.RootFolder
	Link domain.LinkMode
	// TitleCount is how many titles have tracked files in the folder.
	TitleCount int
	// ReviewCount is how many of its folders wait in scan review. Removal deletes these records.
	ReviewCount int
}

// HardlinkCheck says whether imports from qBittorrent's download folder can be hardlinks.
type HardlinkCheck struct {
	DownloadPath string
	Folders      []FolderLink
	// Problem says why the links are unknown.
	Problem string
}

// AddRootFolder stores a folder imports of one kind go to. It must exist and be writable.
func (s *LibraryService) AddRootFolder(ctx context.Context, kind domain.MediaKind, path string) (FolderLink, error) {
	if !filepath.IsAbs(path) {
		return FolderLink{}, ErrInvalidRootFolder.With("the path must be absolute")
	}
	path = filepath.Clean(path)
	info, err := s.files.Stat(path)
	if err != nil {
		return FolderLink{}, ErrInvalidRootFolder.With("%s doesn't exist or can't be read", path)
	}
	if !info.IsDir() {
		return FolderLink{}, ErrInvalidRootFolder.With("%s isn't a folder", path)
	}
	probe := filepath.Join(path, writeProbeName)
	if err := s.files.MkdirAll(probe); err != nil {
		return FolderLink{}, ErrInvalidRootFolder.With("Magpie can't write to %s", path)
	}
	if err := s.files.Remove(probe); err != nil {
		return FolderLink{}, err
	}
	folders, err := s.library.RootFolders(ctx)
	if err != nil {
		return FolderLink{}, err
	}
	if slices.ContainsFunc(folders, func(f domain.RootFolder) bool { return f.Path == path }) {
		return FolderLink{}, ErrRootFolderExists
	}
	folder := domain.RootFolder{ID: domain.NewID[string](), Kind: kind, Path: path, Device: info.Device}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		return repositories.InsertRootFolder(s.db.Conn(ctx), folder, s.clock.Now().UTC())
	})
	if err != nil {
		return FolderLink{}, err
	}
	check := s.linksTo(ctx, []domain.RootFolder{folder})
	return check.Folders[0], nil
}

// RemoveRootFolder forgets a root folder and the files in it, publishing FileDeleted{ROOT_FOLDER_REMOVED}
// for each. The files stay on disk.
func (s *LibraryService) RemoveRootFolder(ctx context.Context, id string) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		files, err := repositories.FilesIn(s.db.Conn(ctx), "root_folder_id = ?", id)
		if err != nil {
			return err
		}
		events, err := s.forget(ctx, repositories.PublicFiles(files), events.DeleteRootFolderRemoved)
		if err != nil {
			return err
		}
		result := s.db.Conn(ctx).Where("id = ?", id).Delete(&models.RootFolderRow{})
		if result.Error == nil && result.RowsAffected == 0 {
			return repositories.ErrRootFolderNotFound
		}
		if result.Error != nil {
			return result.Error
		}
		if err := s.db.Conn(ctx).Where("root_folder_id = ?", id).Delete(&models.ScanFolderRow{}).Error; err != nil {
			return err
		}
		return s.publish(ctx, events...)
	})
}

// HardlinkCheck compares qBittorrent's download folder with every root folder.
func (s *LibraryService) HardlinkCheck(ctx context.Context) (HardlinkCheck, error) {
	folders, err := s.library.RootFolders(ctx)
	if err != nil {
		return HardlinkCheck{}, err
	}
	use, err := s.library.RootFolderUse(ctx)
	if err != nil {
		return HardlinkCheck{}, err
	}
	check := s.linksTo(ctx, folders)
	for i, folder := range check.Folders {
		check.Folders[i].TitleCount = use[folder.ID].Titles
		check.Folders[i].ReviewCount = use[folder.ID].Reviews
	}
	return check, nil
}

func (s *LibraryService) linksTo(ctx context.Context, folders []domain.RootFolder) HardlinkCheck {
	check := HardlinkCheck{Folders: make([]FolderLink, 0, len(folders))}
	unknown := func(problem string) HardlinkCheck {
		check.Problem = problem
		for _, f := range folders {
			check.Folders = append(check.Folders, FolderLink{RootFolder: f, Link: domain.LinkUnknown})
		}
		return check
	}
	path, err := s.downloads.SavePath(ctx)
	if err != nil {
		return unknown(fmt.Sprintf("Couldn't ask qBittorrent where it saves downloads: %v", err))
	}
	if path == "" {
		return unknown("qBittorrent hasn't said where it saves downloads; check the connection in Settings → Connections")
	}
	check.DownloadPath = path
	if _, err := s.files.Stat(path); err != nil {
		return unknown(fmt.Sprintf("Magpie can't see %s; set the path mapping in Settings → Connections", path))
	}
	for _, f := range folders {
		link := domain.LinkUnknown
		if same, err := s.files.SameDevice(path, f.Path); err == nil && same {
			link = domain.LinkHardlink
		} else if err == nil {
			link = domain.LinkCopy
		}
		check.Folders = append(check.Folders, FolderLink{RootFolder: f, Link: link})
	}
	return check
}
