package services

import (
	"cmp"
	"context"
	"slices"

	"magpie/internal/clients"
	"magpie/internal/domain"
)

type LibraryService struct {
	*Base
	files     clients.FileSystem
	prober    clients.MediaProber
	hasher    clients.Hasher
	downloads clients.DownloadLocation
	jellyfin  clients.JellyfinLibrary
	space     clients.DiskSpace
}

func NewLibraryService(
	base *Base, files clients.FileSystem, prober clients.MediaProber, hasher clients.Hasher, downloads clients.DownloadLocation,
	jellyfin clients.JellyfinLibrary, space clients.DiskSpace,
) *LibraryService {
	return &LibraryService{
		Base: base, files: files, prober: prober, hasher: hasher, downloads: downloads, jellyfin: jellyfin, space: space,
	}
}

// publish sends the events of a transaction in their order. Call it after the last write: the handlers of
// other contexts run at once, and they read Library's rows in the same transaction.
func (s *LibraryService) publish(ctx context.Context, events ...domain.Message) error {
	for _, e := range events {
		if err := s.events.Publish(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// FilesForTitle lists a title's media files, newest first.
func (s *LibraryService) FilesForTitle(ctx context.Context, title domain.TitleID) ([]domain.MediaFile, error) {
	return s.library.FilesForTitle(ctx, title)
}

// FilesForTitles lists the files of several titles for the library tables.
func (s *LibraryService) FilesForTitles(ctx context.Context, titles []domain.TitleID, f domain.FileFilter) ([]domain.MediaFile, error) {
	return s.library.FilesForTitles(ctx, titles, f)
}

// TitleCoverage is one series row's coverage on the TV page.
type TitleCoverage struct {
	Title             domain.TitleID
	EpisodesWanted    int
	EpisodesWithFile  int
	EpisodesAvailable int
	SizeBytes         int64
}

// Missing counts the wanted episodes without a file.
func (c TitleCoverage) Missing() int {
	return c.EpisodesWanted - c.EpisodesWithFile
}

// Coverage counts each title's wanted episodes, and those of them with a file and available, in the sort's
// order. Files of episodes Catalog does not want never count, so they cannot hide a missing wanted episode.
func (s *LibraryService) Coverage(ctx context.Context, titles []domain.TitleID, order domain.CoverageSort) ([]TitleCoverage, error) {
	coverage, err := s.coverage(ctx, titles)
	if err != nil {
		return nil, err
	}
	if order == domain.CoverageSortMissing {
		slices.SortStableFunc(coverage, func(a, b TitleCoverage) int { return cmp.Compare(b.Missing(), a.Missing()) })
	}
	return coverage, nil
}

func (s *LibraryService) coverage(ctx context.Context, titles []domain.TitleID) ([]TitleCoverage, error) {
	wanted, err := s.catalog.WantedEpisodeIDs(ctx, domain.WantedScopesOf(titles))
	if err != nil {
		return nil, err
	}
	files, err := s.library.FilesOfTitles(ctx, titles)
	if err != nil {
		return nil, err
	}
	coverage := make([]TitleCoverage, 0, len(titles))
	for _, title := range titles {
		c := TitleCoverage{Title: title, EpisodesWanted: len(wanted[title]), SizeBytes: files[title].SizeBytes}
		for _, episode := range wanted[title] {
			available, withFile := files[title].Episodes[episode]
			if withFile {
				c.EpisodesWithFile++
			}
			if available {
				c.EpisodesAvailable++
			}
		}
		coverage = append(coverage, c)
	}
	return coverage, nil
}

// File returns one media file, or ErrFileNotFound.
func (s *LibraryService) File(ctx context.Context, id domain.MediaFileID) (domain.MediaFile, error) {
	return s.library.File(ctx, id)
}
