package services

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/owner"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

const (
	hiddenPrefix = "."
	// scanStaleAfter lets a new scan start when one that claims to be running hasn't finished in this long,
	// as after a crash. It is also the time limit of a scan, so two never overlap.
	scanStaleAfter = time.Hour
	// firstRevision is the revision of a scanned file's quality: nothing says it's a repack.
	firstRevision = 1
)

var (
	// tmdbHintPattern finds Jellyfin's [tmdbid-N] and Plex's {tmdb-N}, also with "=".
	tmdbHintPattern = regexp.MustCompile(`(?i)[\[{]tmdb(?:id)?[-=](\d+)[\]}]`)
	// idTagPattern finds any provider ID tag, to drop from the title.
	idTagPattern     = regexp.MustCompile(`(?i)\s*[\[{](?:tmdb|tvdb|imdb)(?:id)?[-=][^\]}]*[\]}]`)
	titleYearPattern = regexp.MustCompile(`^(.+?)\s*\((\d{4})\)$`)
)

// ScanOptions are the Settings → Library choices for scans.
type ScanOptions struct {
	// RenameMatched moves a matched folder's videos and their sidecars to the fixed naming.
	RenameMatched bool `json:"renameMatched"`
}

// ScanState is the last scan's run.
type ScanState struct {
	Running    bool       `json:"running"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// Reported is how many folders the last run reported or relinked.
	Reported int    `json:"reported"`
	Error    string `json:"error"`
}

// ScanStatus is the last scan and the folders scans have found so far.
type ScanStatus struct {
	ScanState
	repositories.ScanCounts
	Options ScanOptions
}

var (
	scanOptionsKey = settings.NewKey(owner.Library, "scan.options", ScanOptions{})
	scanStateKey   = settings.NewKey(owner.Library, "scan.state", ScanState{})
)

// parseFolder reads a library folder's name: the TMDB tag, then "Title (Year)", else a release-style name.
func parseFolder(name string, kind domain.MediaKind) (title string, year *int, hint *domain.TmdbID) {
	if m := tmdbHintPattern.FindStringSubmatch(name); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			hint = ptr(domain.TmdbID(id))
		}
	}
	bare := strings.TrimSpace(idTagPattern.ReplaceAllString(name, ""))
	if m := titleYearPattern.FindStringSubmatch(bare); m != nil {
		y, _ := strconv.Atoi(m[2])
		return strings.TrimSpace(m[1]), &y, hint
	}
	if r, err := parse.ParseRelease(bare, kind); err == nil && r.Title != "" && r.Year > 0 {
		return r.Title, &r.Year, hint
	}
	return bare, nil, hint
}

func ptr[T any](v T) *T { return &v }

// StartScan queues a library scan unless one is running.
func (s *LibraryService) StartScan(ctx context.Context) (ScanStatus, error) {
	now := s.clock.Now().UTC()
	err := s.db.Write(ctx, func(ctx context.Context) error {
		state, err := scanStateKey.Get(ctx, s.settings)
		if err != nil {
			return err
		}
		if state.Running && state.StartedAt != nil && now.Sub(*state.StartedAt) < scanStaleAfter {
			return nil
		}
		if err := scanStateKey.Set(ctx, s.settings, ScanState{Running: true, StartedAt: &now}); err != nil {
			return err
		}
		return s.jobs.Enqueue(ctx, ScanLibrary{}, gusset.EnqueueOptions{Unique: true})
	})
	if err != nil {
		return ScanStatus{}, err
	}
	return s.ScanStatus(ctx)
}

// ScanStatus is the last scan and the scan folders by status.
func (s *LibraryService) ScanStatus(ctx context.Context) (ScanStatus, error) {
	state, err := scanStateKey.Get(ctx, s.settings)
	if err != nil {
		return ScanStatus{}, err
	}
	counts, err := s.library.ScanCounts(ctx)
	if err != nil {
		return ScanStatus{}, err
	}
	options, err := scanOptionsKey.Get(ctx, s.settings)
	return ScanStatus{ScanState: state, ScanCounts: counts, Options: options}, err
}

func (s *LibraryService) SetScanOptions(ctx context.Context, options ScanOptions) error {
	return scanOptionsKey.Set(ctx, s.settings, options)
}

// scan walks the root folders and reports each top-level folder that holds no media file yet. The outcome
// is recorded even when a shutdown stops it, so the status never stays running.
func (s *LibraryService) scan(ctx context.Context, _ ScanLibrary) error {
	reported, scanErr := s.scanRoots(ctx)
	state, err := scanStateKey.Get(context.WithoutCancel(ctx), s.settings)
	if err != nil {
		return errors.Join(scanErr, err)
	}
	finished := s.clock.Now().UTC()
	state.Running, state.FinishedAt, state.Reported, state.Error = false, &finished, reported, ""
	if scanErr != nil {
		state.Error = scanErr.Error()
	}
	return errors.Join(scanErr, scanStateKey.Set(context.WithoutCancel(ctx), s.settings, state))
}

// scanRoots publishes FolderFound for new folders and folders still waiting for Catalog, and relinks matched
// folders that had no playable video before.
func (s *LibraryService) scanRoots(ctx context.Context) (int, error) {
	roots, err := s.library.RootFolders(ctx)
	if err != nil {
		return 0, err
	}
	known, err := s.library.ScanFolders(ctx)
	if err != nil {
		return 0, err
	}
	byPath := map[string]models.ScanFolderRow{}
	for _, row := range known {
		byPath[row.Path] = row
	}
	held, err := s.foldersHoldingFiles(ctx, roots)
	if err != nil {
		return 0, err
	}
	var found []models.ScanFolderRow
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		dirs, err := s.topFolders(root.Path)
		if err != nil {
			return 0, err
		}
		for _, dir := range dirs {
			row, seen := byPath[dir]
			if held[dir] || row.Status == repositories.ScanFolderLinked {
				continue
			}
			if !seen {
				row = models.ScanFolderRow{Path: dir, RootFolderID: root.ID, Kind: root.Kind}
			}
			found = append(found, row)
		}
	}
	return len(found), s.reportFolders(ctx, found)
}

// reportFolders asks Catalog about each folder, or relinks one Catalog already matched.
func (s *LibraryService) reportFolders(ctx context.Context, folders []models.ScanFolderRow) error {
	now := s.clock.Now().UTC()
	return s.db.Write(ctx, func(ctx context.Context) error {
		var messages []domain.Message
		for _, row := range folders {
			matched := row.Status == repositories.ScanFolderIgnored && row.TitleID != nil
			row.Status, row.UpdatedAt = repositories.ScanFolderFound, now
			row.FoundAt = cmp.Or(row.FoundAt, now)
			if err := repositories.SaveScanFolder(s.db.Conn(ctx), row); err != nil {
				return err
			}
			if matched {
				if err := s.queueLink(ctx, row.Path); err != nil {
					return err
				}
				continue
			}
			title, year, hint := parseFolder(filepath.Base(row.Path), row.Kind)
			messages = append(messages, events.FolderFound{Path: row.Path, Kind: row.Kind, ParsedTitle: title, Year: year, TmdbHint: hint})
		}
		return s.publish(ctx, messages...)
	})
}

// queueLink adds one link job for a folder, also when two events ask for it. Two links of one folder never run
// at the same time.
func (s *LibraryService) queueLink(ctx context.Context, folder string) error {
	return s.jobs.Enqueue(ctx, LinkScanFolder{Folder: folder}, gusset.EnqueueOptions{Unique: true})
}

// topFolders lists a root's folders, leaving out hidden ones such as the staging folder.
func (s *LibraryService) topFolders(root string) ([]string, error) {
	var dirs []string
	err := s.files.Walk(root, func(path string, info clients.FileInfo) error {
		switch {
		case path == root:
			return nil
		case !info.IsDir():
			return nil
		case !strings.HasPrefix(filepath.Base(path), hiddenPrefix):
			dirs = append(dirs, path)
		}
		return fs.SkipDir
	})
	return dirs, err
}

// foldersHoldingFiles are the top-level folders that already hold a media file.
func (s *LibraryService) foldersHoldingFiles(ctx context.Context, roots []domain.RootFolder) (map[string]bool, error) {
	paths, err := s.library.MediaFilePaths(ctx)
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, path := range paths {
		for _, root := range roots {
			if top, ok := topFolderOf(root.Path, path); ok {
				held[top] = true
			}
		}
	}
	return held, nil
}

// topFolderOf is the folder directly under root that holds path.
func topFolderOf(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	first, _, nested := strings.Cut(filepath.ToSlash(rel), pathSeparator)
	if !nested {
		return "", false
	}
	return filepath.Join(root, first), true
}

// QueueLink records the title Catalog matched a scan folder to and queues linking its files, unless they
// are linked already.
func (s *LibraryService) QueueLink(ctx context.Context, matched events.ScanFolderMatched) error {
	row, err := repositories.ScanFolderIn(s.db.Conn(ctx), matched.Folder)
	switch {
	case errors.Is(err, repositories.ErrScanFolderMissing):
		if row, err = s.unreportedFolder(ctx, matched.Folder); err != nil {
			return err
		}
	case err != nil:
		return err
	case row.Status == repositories.ScanFolderLinked:
		return nil
	}
	row.TitleID, row.Status, row.UpdatedAt = &matched.Title, repositories.ScanFolderFound, s.clock.Now().UTC()
	if err := repositories.SaveScanFolder(s.db.Conn(ctx), row); err != nil {
		return err
	}
	return s.queueLink(ctx, matched.Folder)
}

// unreportedFolder is a scan folder row for a folder no scan reported, found by the root folder holding it.
func (s *LibraryService) unreportedFolder(ctx context.Context, folder string) (models.ScanFolderRow, error) {
	roots, err := s.library.RootFolders(ctx)
	if err != nil {
		return models.ScanFolderRow{}, err
	}
	for _, root := range roots {
		if filepath.Dir(folder) == root.Path {
			now := s.clock.Now().UTC()
			return models.ScanFolderRow{Path: folder, RootFolderID: root.ID, Kind: root.Kind, FoundAt: now}, nil
		}
	}
	return models.ScanFolderRow{}, repositories.ErrRootFolderNotFound
}

// linkPlan is what linking a scan folder will store.
type linkPlan struct {
	folder models.ScanFolderRow
	title  domain.Title
	root   domain.RootFolder
	videos []plannedVideo
}

// linkFolder links a matched folder's playable videos to its title where they are, or at the fixed naming
// when the admin opted in, and publishes FileImported{LIBRARY_SCAN} for each. A folder with none is IGNORED.
func (s *LibraryService) linkFolder(ctx context.Context, job LinkScanFolder) error {
	folder := job.Folder
	row, err := repositories.ScanFolderIn(s.db.Conn(ctx), folder)
	if errors.Is(err, repositories.ErrScanFolderMissing) {
		return nil
	}
	if err != nil || row.Status == repositories.ScanFolderLinked || row.TitleID == nil {
		return err
	}
	title, err := s.catalog.Title(ctx, *row.TitleID)
	if errors.Is(err, apperr.ErrNotFound) {
		slog.WarnContext(ctx, "library: the title a scan folder matched is gone", "folder", folder, "title", *row.TitleID)
		return nil
	}
	if err != nil {
		return err
	}
	roots, err := s.library.RootFolders(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(roots, func(r domain.RootFolder) bool { return r.ID == row.RootFolderID })
	if i < 0 {
		return nil
	}
	plan := linkPlan{folder: row, title: title, root: roots[i]}
	if err := s.planLink(ctx, &plan); err != nil {
		return err
	}
	if len(plan.videos) == 0 {
		return s.db.Write(ctx, func(ctx context.Context) error {
			return repositories.SetScanFolderStatus(s.db.Conn(ctx), folder, repositories.ScanFolderIgnored, s.clock.Now().UTC())
		})
	}
	options, err := scanOptionsKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	if options.RenameMatched {
		s.renameLinked(&plan)
	}
	placed, err := s.inspect(ctx, plan.videos)
	if err != nil {
		return err
	}
	// Renamed files are already in their new place, so their records must be written even during shutdown.
	if err := s.commitLink(context.WithoutCancel(ctx), plan, placed); err != nil {
		return err
	}
	targets := make([]string, 0, len(placed))
	for _, v := range placed {
		targets = append(targets, v.target)
	}
	s.refreshFolders(ctx, targets)
	return nil
}

// planLink picks the folder's videos to link: not samples, not linked already, the largest one for a movie,
// and the ones whose names give an episode for a series. Subtitles named after a video become its sidecars.
func (s *LibraryService) planLink(ctx context.Context, plan *linkPlan) error {
	sources, err := s.walk(plan.folder.Path)
	if err != nil {
		return err
	}
	stored, err := s.library.MediaFilePaths(ctx)
	if err != nil {
		return err
	}
	var index episodeIndex
	if plan.title.Kind == domain.MediaKindSeries {
		if index.episodes, err = s.catalog.Episodes(ctx, plan.title.ID); err != nil {
			return err
		}
	}
	covered := map[domain.EpisodeID]bool{}
	for _, source := range sources {
		if source.kind != domain.FileVideo || slices.Contains(stored, source.abs) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		video, ok, err := s.scannedVideo(ctx, plan.title, source, index)
		if err != nil {
			return err
		}
		if !ok || slices.ContainsFunc(video.episodes, func(e domain.EpisodeRef) bool { return covered[e.Episode] }) {
			continue
		}
		for _, e := range video.episodes {
			covered[e.Episode] = true
		}
		video.sidecars = scannedSidecars(video.source.abs, sources)
		plan.videos = append(plan.videos, video)
	}
	if plan.title.Kind == domain.MediaKindMovie && len(plan.videos) > 1 {
		largest := slices.MaxFunc(plan.videos, func(a, b plannedVideo) int { return cmp.Compare(a.source.size, b.source.size) })
		plan.videos = []plannedVideo{largest}
	}
	return nil
}

// scannedVideo probes a video and maps it to its episodes; ok is false for a sample or an episode it can't tell.
func (s *LibraryService) scannedVideo(ctx context.Context, title domain.Title, source sourceFile, index episodeIndex) (plannedVideo, bool, error) {
	info, err := s.prober.Probe(ctx, source.abs)
	if err != nil && !errors.Is(err, clients.ErrProbeFailed) {
		return plannedVideo{}, false, err
	}
	video := plannedVideo{source: source, info: info, target: source.abs, episodes: []domain.EpisodeRef{}}
	minutes := title.RuntimeMinutes
	if title.Kind == domain.MediaKindSeries {
		episodes, ok := index.fromName(source.abs, "")
		if !ok {
			slog.InfoContext(ctx, "library: left out a scanned video whose episode its name doesn't give", "path", source.abs)
			return plannedVideo{}, false, nil
		}
		video.episodes = refs(episodes)
		minutes = cmp.Or(episodes[0].RuntimeMinutes, minutes)
	}
	return video, !isSample(info.Duration.Std(), time.Duration(minutes)*time.Minute), nil
}

// scannedSidecars are the subtitles beside a video, named after it, with a language in their names.
func scannedSidecars(video string, sources []sourceFile) []plannedSidecar {
	prefix := stem(video) + sidecarJoin
	var sidecars []plannedSidecar
	for _, source := range sources {
		if source.kind != domain.FileSubtitle || !strings.HasPrefix(source.abs, prefix) {
			continue
		}
		if tag, ok := parse.ParseSubtitleLanguage(source.abs); ok {
			sidecars = append(sidecars, plannedSidecar{source: source, sidecar: events.Sidecar{
				Path: source.abs, Language: tag.Language, Forced: tag.Forced, SDH: tag.SDH,
			}})
		}
	}
	return sidecars
}

// renameLinked moves the plan's videos and their sidecars to the fixed naming. A video that can't move stays
// where it is and is linked there.
func (s *LibraryService) renameLinked(plan *linkPlan) {
	moves := make([]fileMove, len(plan.videos))
	for i, v := range plan.videos {
		ext := strings.ToLower(filepath.Ext(v.source.abs))
		moves[i] = fileMove{from: v.source.abs, to: moviePath(plan.root.Path, plan.title, ext)}
		if plan.title.Kind == domain.MediaKindSeries {
			moves[i].to = episodePath(plan.root.Path, plan.title, v.episodes, ext)
		}
	}
	for i, result := range s.moveFiles(moves) {
		if result.err != nil {
			slog.Warn("library: a scanned video stays where it is", "path", moves[i].from, "want", moves[i].to, "error", result.err)
			continue
		}
		v := &plan.videos[i]
		v.target = moves[i].to
		for j := range v.sidecars {
			sc := &v.sidecars[j].sidecar
			sc.Path = stem(v.target) + strings.TrimPrefix(sc.Path, stem(moves[i].from))
		}
		s.removeEmptyDirs(filepath.Dir(moves[i].from), filepath.Dir(plan.folder.Path))
	}
}

// inspect reads each video's size, ETag and OSHash where it now lies.
func (s *LibraryService) inspect(ctx context.Context, videos []plannedVideo) ([]placedVideo, error) {
	placed := make([]placedVideo, 0, len(videos))
	for _, v := range videos {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := s.files.Stat(v.target)
		if err != nil {
			return nil, err
		}
		osHash, err := s.hasher.OSHash(v.target)
		if err != nil {
			return nil, err
		}
		placed = append(placed, placedVideo{plannedVideo: v, size: info.Size, etag: etagOf(info), osHash: osHash})
	}
	return placed, nil
}

// commitLink stores the videos as LIBRARY_SCAN media files with no download, marks the folder LINKED, and
// publishes FileImported for each video, all at once.
func (s *LibraryService) commitLink(ctx context.Context, plan linkPlan, placed []placedVideo) error {
	now := s.clock.Now().UTC()
	return s.db.Write(ctx, func(ctx context.Context) error {
		row, err := repositories.ScanFolderIn(s.db.Conn(ctx), plan.folder.Path)
		if err != nil || row.Status == repositories.ScanFolderLinked {
			return err
		}
		var events []domain.Message
		for _, v := range placed {
			file := domain.StoredFile{
				MediaFile: domain.MediaFile{
					ID: domain.NewID[domain.MediaFileID](), Title: plan.title.ID, Episodes: v.episodes,
					RootFolder: plan.root.Path, Path: v.target, Size: v.size,
					Quality: scannedQuality(v.source.abs, plan.title.Kind, v.info), ReleaseName: scannedReleaseName(v.source.abs, plan.title.Kind),
					OSHash: v.osHash, MediaInfo: v.info, Origin: domain.OriginLibraryScan, ImportedAt: now, Available: true,
				},
				RootFolderID: plan.root.ID,
				ETag:         v.etag,
			}
			if err := repositories.InsertMediaFile(s.db.Conn(ctx), file); err != nil {
				return err
			}
			events = append(events, importedEvents(importedEvent(file, v.sidecars))...)
		}
		if err := repositories.SetScanFolderStatus(s.db.Conn(ctx), plan.folder.Path, repositories.ScanFolderLinked, now); err != nil {
			return err
		}
		return s.publish(ctx, events...)
	})
}

type widthQuality struct {
	minWidth int
	quality  parse.QualityID
}

// widthQualities guess a quality from the picture width when the name gives none, as Sonarr does: HDTV at
// that resolution. Widths allow for cropped and scope pictures.
var widthQualities = []widthQuality{
	{minWidth: 3200, quality: parse.QualityHDTV2160p},
	{minWidth: 1800, quality: parse.QualityHDTV1080p},
	{minWidth: 1200, quality: parse.QualityHDTV720p},
	{minWidth: 1, quality: parse.QualitySDTV},
}

// scannedQuality is the quality the file's name gives, else one guessed from its width. The name is parsed
// without its extension, which alone would give every .mkv the same quality.
func scannedQuality(path string, kind domain.MediaKind, info domain.MediaInfo) domain.Quality {
	if r, err := parse.ParseFile(stem(path), kind); err == nil && r.Quality.ID != int(parse.QualityUnknown) {
		return r.Quality
	}
	id := parse.QualityUnknown
	if i := slices.IndexFunc(widthQualities, func(w widthQuality) bool { return info.Width >= w.minWidth }); i >= 0 {
		id = widthQualities[i].quality
	}
	def, _ := parse.QualityByID(id)
	return def.Quality(firstRevision)
}

// scannedReleaseName keeps a file name that reads like a release, for subtitle matching; other names give "".
func scannedReleaseName(path string, kind domain.MediaKind) string {
	name := filepath.Base(stem(path))
	if r, err := parse.ParseRelease(name, kind); err == nil && r.Group != "" {
		return name
	}
	return ""
}
