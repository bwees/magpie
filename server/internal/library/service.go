package library

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/library/api"
	"magpie/internal/platform/bus"
	"magpie/internal/platform/db"
	"magpie/internal/platform/jobs"
	"magpie/internal/platform/settings"

	"go.uber.org/fx"
)

type Deps struct {
	fx.In

	DB        *db.DB
	Repo      *Repository
	Catalog   catalogapi.Reader
	Files     FileSystem
	Prober    MediaProber
	Hasher    Hasher
	Downloads DownloadLocation
	Jellyfin  JellyfinLibrary
	Disks     DiskSpace
	Bus       *bus.Bus
	Jobs      jobs.Enqueuer
	Store     *settings.Store
}

// Service imports downloads into the library, keeps the root folders and serves the files of a title.
type Service struct {
	deps      Deps
	now       func() time.Time
	watchSync sync.Mutex
}

func NewService(deps Deps) *Service {
	return &Service{deps: deps, now: time.Now}
}

// FilesForTitle lists a title's media files, newest first.
func (s *Service) FilesForTitle(ctx context.Context, title domain.TitleID) ([]api.MediaFile, error) {
	return s.deps.Repo.FilesForTitle(ctx, title)
}

// FilesForTitles lists the files of several titles for the library tables.
func (s *Service) FilesForTitles(ctx context.Context, titles []domain.TitleID, f api.FileFilter) ([]api.MediaFile, error) {
	return s.deps.Repo.FilesForTitles(ctx, titles, f)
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
	scopes := make([]catalogapi.WantedScope, 0, len(titles))
	for _, title := range titles {
		scopes = append(scopes, catalogapi.WantedScope{Title: title})
	}
	wanted, err := s.deps.Catalog.WantedEpisodeIDs(ctx, scopes)
	if err != nil {
		return nil, err
	}
	files, err := s.deps.Repo.FilesOfTitles(ctx, titles)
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

// File returns one media file, or api.ErrNotFound.
func (s *Service) File(ctx context.Context, id domain.MediaFileID) (api.MediaFile, error) {
	return s.deps.Repo.File(ctx, id)
}
