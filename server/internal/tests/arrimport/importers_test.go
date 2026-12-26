package arrimport_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
	"magpie/internal/workflows"
)

const (
	importCustomFormats scripted.Method = "QualityImporter.ImportCustomFormats"
	importMediaFiles    scripted.Method = "FileImporter.ImportMediaFiles"
)

var (
	_ workflows.TitleImporter    = (*titleImporter)(nil)
	_ workflows.QualityImporter  = (*qualityImporter)(nil)
	_ workflows.FileImporter     = (*fileImporter)(nil)
	_ workflows.TimelineImporter = (*timelineImporter)(nil)
)

type titleKey struct {
	kind domain.MediaKind
	tmdb domain.TmdbID
}

type episodeKey struct {
	title          domain.TitleID
	season, number int
}

type titleImporter struct {
	// seasons has the episode count of each season that TMDB knows.
	seasons map[domain.TmdbID]map[int]int

	mu       sync.Mutex
	titles   map[titleKey]domain.TitleID
	episodes map[episodeKey]domain.EpisodeID
	created  []domain.ImportTitle
}

func newTitleImporter(seasons map[domain.TmdbID]map[int]int) *titleImporter {
	return &titleImporter{seasons: seasons, titles: map[titleKey]domain.TitleID{}, episodes: map[episodeKey]domain.EpisodeID{}}
}

func (f *titleImporter) ImportTitles(_ context.Context, in []domain.ImportTitle) (domain.ImportedTitles, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := domain.ImportedTitles{Titles: map[domain.SourceKey]domain.TitleID{}, Episodes: map[domain.SourceKey]domain.EpisodeID{}}
	for _, title := range in {
		key := titleKey{title.Kind, title.Tmdb}
		if _, ok := f.titles[key]; !ok {
			f.titles[key] = domain.NewID[domain.TitleID]()
			f.created = append(f.created, title)
		}
		out.Titles[title.Source] = f.titles[key]
		for _, e := range title.Episodes {
			if e.Number < 1 || e.Number > f.seasons[title.Tmdb][e.Season] {
				continue
			}
			key := episodeKey{out.Titles[title.Source], e.Season, e.Number}
			if _, ok := f.episodes[key]; !ok {
				f.episodes[key] = domain.NewID[domain.EpisodeID]()
			}
			out.Episodes[e.Source] = f.episodes[key]
		}
	}
	return out, nil
}

// Created lists each title one time, in the order of the import.
func (f *titleImporter) Created() []domain.ImportTitle {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.created)
}

// qualityImporter merges formats and profiles that have the same name.
type qualityImporter struct {
	scripted.Script

	mu        sync.Mutex
	formats   map[string]domain.CustomFormatID
	profiles  map[string]domain.ProfileID
	imported  map[domain.ProfileID]domain.ImportQualityProfile
	blocklist []domain.ImportBlockedRelease
}

func newQualityImporter() *qualityImporter {
	return &qualityImporter{
		formats: map[string]domain.CustomFormatID{}, profiles: map[string]domain.ProfileID{},
		imported: map[domain.ProfileID]domain.ImportQualityProfile{},
	}
}

func (f *qualityImporter) ImportCustomFormats(ctx context.Context, in []domain.ImportCustomFormat) (map[domain.SourceKey]domain.CustomFormatID, error) {
	if err := f.Enter(ctx, importCustomFormats); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[domain.SourceKey]domain.CustomFormatID{}
	for _, format := range in {
		name := strings.ToLower(format.Name)
		if _, ok := f.formats[name]; !ok {
			f.formats[name] = domain.NewID[domain.CustomFormatID]()
		}
		out[format.Source] = f.formats[name]
	}
	return out, nil
}

func (f *qualityImporter) ImportQualityProfiles(_ context.Context, in []domain.ImportQualityProfile) (map[domain.SourceKey]domain.ProfileID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[domain.SourceKey]domain.ProfileID{}
	for _, profile := range in {
		name := strings.ToLower(profile.Name)
		if _, ok := f.profiles[name]; !ok {
			f.profiles[name] = domain.NewID[domain.ProfileID]()
			f.imported[f.profiles[name]] = profile
		}
		out[profile.Source] = f.profiles[name]
	}
	return out, nil
}

func (f *qualityImporter) ImportDelayProfiles(context.Context, []domain.ImportDelayProfile) error {
	return nil
}

func (f *qualityImporter) ImportBlocklist(_ context.Context, in []domain.ImportBlockedRelease) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range in {
		if !slices.ContainsFunc(f.blocklist, func(r domain.ImportBlockedRelease) bool { return r.Source == row.Source }) {
			f.blocklist = append(f.blocklist, row)
		}
	}
	return nil
}

func (f *qualityImporter) Blocklist() []domain.ImportBlockedRelease {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.blocklist)
}

// Profile is the import that made the profile.
func (f *qualityImporter) Profile(id domain.ProfileID) (domain.ImportQualityProfile, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.imported[id]
	return p, ok
}

type fileImporter struct {
	scripted.Script
	videos []string

	mu       sync.Mutex
	roots    []string
	ids      map[domain.SourceKey]domain.MediaFileID
	imported []domain.ImportMediaFile
}

func newFileImporter(videos ...string) *fileImporter {
	return &fileImporter{videos: videos, ids: map[domain.SourceKey]domain.MediaFileID{}}
}

func (f *fileImporter) ImportRootFolders(_ context.Context, in []domain.ImportRootFolder) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, root := range in {
		f.roots = append(f.roots, root.Path)
	}
	return nil
}

func (f *fileImporter) ImportMediaFiles(ctx context.Context, in []domain.ImportMediaFile) (map[domain.SourceKey]domain.MediaFileID, error) {
	if err := f.Enter(ctx, importMediaFiles); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[domain.SourceKey]domain.MediaFileID{}
	for _, file := range in {
		inRoot := func(root string) bool { return strings.HasPrefix(file.Path, root+string(filepath.Separator)) }
		if !slices.Contains(f.videos, file.Path) || !slices.ContainsFunc(f.roots, inRoot) {
			continue
		}
		if _, ok := f.ids[file.Source]; !ok {
			f.ids[file.Source] = domain.NewID[domain.MediaFileID]()
			f.imported = append(f.imported, file)
		}
		out[file.Source] = f.ids[file.Source]
	}
	return out, nil
}

// Files lists each file one time, in the order of the import.
func (f *fileImporter) Files() []domain.ImportMediaFile {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.imported)
}

type timelineImporter struct {
	mu   sync.Mutex
	rows []domain.ImportTimelineEvent
}

func (f *timelineImporter) ImportTimeline(_ context.Context, in []domain.ImportTimelineEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range in {
		if !slices.ContainsFunc(f.rows, func(r domain.ImportTimelineEvent) bool { return r.Source == row.Source }) {
			f.rows = append(f.rows, row)
		}
	}
	return nil
}

func (f *timelineImporter) Rows() []domain.ImportTimelineEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.rows)
}
