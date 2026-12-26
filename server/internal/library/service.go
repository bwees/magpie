package library

import (
	"cmp"
	"context"
	"slices"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/library/api"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

// Service imports downloads into the library, keeps the root folders and serves the files of a title.
type Service struct {
	repo      *Repository
	db        *db.DB
	events    *gusset.Events
	jobs      *gusset.Jobs
	clock     *gusset.Clock
	store     *settings.Store
	catalog   catalogapi.Reader
	files     FileSystem
	prober    MediaProber
	hasher    Hasher
	downloads DownloadLocation
	jellyfin  JellyfinLibrary
	space     DiskSpace
}

func NewService(
	repo *Repository, d *db.DB, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock, store *settings.Store,
	catalog catalogapi.Reader, files FileSystem, prober MediaProber, hasher Hasher, downloads DownloadLocation,
	jellyfin JellyfinLibrary, space DiskSpace,
) *Service {
	return &Service{
		repo: repo, db: d, events: events, jobs: jobs, clock: clock, store: store,
		catalog: catalog, files: files, prober: prober, hasher: hasher, downloads: downloads,
		jellyfin: jellyfin, space: space,
	}
}

// publish sends the events of a transaction in their order. Call it after the last write: the handlers of
// other contexts run at once, and they read Library's rows in the same transaction.
func (s *Service) publish(ctx context.Context, events ...domain.Message) error {
	for _, e := range events {
		if err := s.events.Publish(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// FilesForTitle lists a title's media files, newest first.
func (s *Service) FilesForTitle(ctx context.Context, title domain.TitleID) ([]api.MediaFile, error) {
	return s.repo.FilesForTitle(ctx, title)
}

// FilesForTitles lists the files of several titles for the library tables.
func (s *Service) FilesForTitles(ctx context.Context, titles []domain.TitleID, f api.FileFilter) ([]api.MediaFile, error) {
	return s.repo.FilesForTitles(ctx, titles, f)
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

// CoverageSort orders Coverage's rows.
type CoverageSort string

func (CoverageSort) Values() []CoverageSort { return []CoverageSort{CoverageSortMissing} }

const (
	// CoverageSortInput keeps the input order.
	CoverageSortInput CoverageSort = ""
	// CoverageSortMissing puts the most missing episodes first; ties keep the input order.
	CoverageSortMissing CoverageSort = "MISSING"
)

// Coverage counts each title's wanted episodes, and those of them with a file and available, in the sort's
// order. Files of episodes Catalog does not want never count, so they cannot hide a missing wanted episode.
func (s *Service) Coverage(ctx context.Context, titles []domain.TitleID, order CoverageSort) ([]TitleCoverage, error) {
	coverage, err := s.coverage(ctx, titles)
	if err != nil {
		return nil, err
	}
	if order == CoverageSortMissing {
		slices.SortStableFunc(coverage, func(a, b TitleCoverage) int { return cmp.Compare(b.Missing(), a.Missing()) })
	}
	return coverage, nil
}

func (s *Service) coverage(ctx context.Context, titles []domain.TitleID) ([]TitleCoverage, error) {
	wanted, err := s.catalog.WantedEpisodeIDs(ctx, catalogapi.WantedScopesOf(titles))
	if err != nil {
		return nil, err
	}
	files, err := s.repo.FilesOfTitles(ctx, titles)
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
func (s *Service) File(ctx context.Context, id domain.MediaFileID) (api.MediaFile, error) {
	return s.repo.File(ctx, id)
}
