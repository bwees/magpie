package library

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/library/api"
	"magpie/internal/platform/jobs"
	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"

	"github.com/mikestefanello/backlite"
)

const (
	watchSyncQueueName  = "library.watch-sync"
	watchSyncInterval   = 6 * time.Hour
	watchSyncStaleAfter = 30 * time.Minute

	// wholeTitle keys a keep that covers a movie or every season of a series.
	wholeTitle = -1

	bytesPerGB = 1 << 30
	day        = 24 * time.Hour

	defaultNeverWatchedDays   = 90
	defaultStaleDays          = 180
	defaultFinishedSeasonDays = 60
	defaultLargeGBPerHour     = 10
)

// SuggestionReason says why the storage page suggests deleting a movie or season.
type SuggestionReason string

const (
	// ReasonNeverWatched: no Jellyfin user started it since it was imported a while ago.
	ReasonNeverWatched SuggestionReason = "NEVER_WATCHED"
	// ReasonStale: nobody has played it for a long time.
	ReasonStale SuggestionReason = "STALE"
	// ReasonFinishedSeason: every episode of the season was watched, and not lately.
	ReasonFinishedSeason SuggestionReason = "FINISHED_SEASON"
	// ReasonLarge only ranks a suggestion: the files take more space per hour than the threshold.
	ReasonLarge SuggestionReason = "LARGE"
)

// StorageThresholds tune the suggestions. A zero turns its rule off.
type StorageThresholds struct {
	NeverWatchedDays   int     `json:"neverWatchedDays"`
	StaleDays          int     `json:"staleDays"`
	FinishedSeasonDays int     `json:"finishedSeasonDays"`
	LargeGBPerHour     float64 `json:"largeGbPerHour"`
}

// WatchSync is the last copy of Jellyfin's play history.
type WatchSync struct {
	Running   bool       `json:"running"`
	StartedAt *time.Time `json:"startedAt"`
	// SyncedAt is the last successful sync.
	SyncedAt *time.Time `json:"syncedAt"`
	Error    string     `json:"error"`
	// PlayedPaths counts the videos Jellyfin reported started or played; MatchedPaths those that are Magpie files.
	PlayedPaths  int `json:"playedPaths"`
	MatchedPaths int `json:"matchedPaths"`
}

// Trusted says the history can tell an unwatched file from one Jellyfin sees at another path.
func (w WatchSync) Trusted() bool {
	return w.SyncedAt != nil && (w.PlayedPaths == 0 || w.MatchedPaths > 0)
}

var (
	storageThresholdsKey = settings.NewKey(owner.Library, "storage.thresholds", StorageThresholds{
		NeverWatchedDays: defaultNeverWatchedDays, StaleDays: defaultStaleDays,
		FinishedSeasonDays: defaultFinishedSeasonDays, LargeGBPerHour: defaultLargeGBPerHour,
	})
	watchSyncKey = settings.NewKey(owner.Library, "storage.watch-sync", WatchSync{})
)

// Watch sums the Jellyfin plays of some files.
type Watch struct {
	// Started: a user finished or started one of the files.
	Started      bool
	LastPlayedAt *time.Time
	// Undated: a play has no date, so LastPlayedAt may not be the latest play.
	Undated bool
	Plays   int
	Viewers int
}

// StorageGroup is a movie, a season, or a whole series' totals.
type StorageGroup struct {
	// Season is nil for a movie or a series' totals.
	Season     *int
	Files      []domain.MediaFileID
	Size       int64
	Duration   time.Duration
	ImportedAt time.Time // the newest file's
	// Episodes counts the episodes with a file; EpisodesWatched those a user finished.
	Episodes        int
	EpisodesWatched int
	Monitored       bool
	Watch           Watch
	Reasons         []SuggestionReason
	Kept            bool
}

type StorageTitle struct {
	Title domain.TitleID
	Name  string
	Kind  domain.MediaKind
	Year  int
	StorageGroup
	// Seasons is empty for a movie.
	Seasons []StorageGroup
}

// StorageDisk is one filesystem holding root folders.
type StorageDisk struct {
	Paths  []string
	Usage  DiskUsage
	Magpie int64
	Error  string
}

type StorageOverview struct {
	Disks      []StorageDisk
	Titles     []StorageTitle
	Sync       WatchSync
	Thresholds StorageThresholds
}

// Storage lists what takes space, biggest title first, with the suggestions the thresholds make.
func (s *Service) Storage(ctx context.Context) (StorageOverview, error) {
	thresholds, err := storageThresholdsKey.Get(ctx, s.deps.Store)
	if err != nil {
		return StorageOverview{}, err
	}
	sync, err := watchSyncKey.Get(ctx, s.deps.Store)
	if err != nil {
		return StorageOverview{}, err
	}
	files, err := s.deps.Repo.files(ctx, allRows)
	if err != nil {
		return StorageOverview{}, err
	}
	watch, err := s.deps.Repo.watchHistory(ctx)
	if err != nil {
		return StorageOverview{}, err
	}
	kept, err := s.deps.Repo.keeps(ctx)
	if err != nil {
		return StorageOverview{}, err
	}
	disks, err := s.disks(ctx, files)
	if err != nil {
		return StorageOverview{}, err
	}
	rules := suggestionRules{StorageThresholds: thresholds, trusted: sync.Trusted(), now: s.now()}
	byTitle := map[domain.TitleID][]storedFile{}
	for _, f := range files {
		byTitle[f.Title] = append(byTitle[f.Title], f)
	}
	overview := StorageOverview{Disks: disks, Titles: []StorageTitle{}, Sync: sync, Thresholds: thresholds}
	if len(byTitle) == 0 {
		return overview, nil
	}
	titles, err := s.deps.Catalog.Titles(ctx, catalogapi.TitleFilter{IDs: slices.Collect(maps.Keys(byTitle))})
	if err != nil {
		return StorageOverview{}, err
	}
	out := make([]StorageTitle, 0, len(titles))
	for _, title := range titles {
		t, err := s.storageTitle(ctx, title, byTitle[title.ID], watch, kept, rules)
		if err != nil {
			return StorageOverview{}, err
		}
		out = append(out, t)
	}
	slices.SortStableFunc(out, func(a, b StorageTitle) int { return cmp.Compare(b.Size, a.Size) })
	overview.Titles = out
	return overview, nil
}

func (s *Service) storageTitle(ctx context.Context, title catalogapi.Title, files []storedFile,
	watch map[domain.MediaFileID][]watchRow, kept map[keepKey]bool, rules suggestionRules,
) (StorageTitle, error) {
	t := StorageTitle{Title: title.ID, Name: title.Name, Kind: title.Kind, Year: title.Year}
	t.StorageGroup = groupOf(files, watch)
	t.Monitored = title.Monitored
	t.Kept = kept[keepKey{Title: title.ID, Season: wholeTitle}]
	if title.Kind != domain.MediaKindSeries {
		t.Reasons = rules.reasons(t.StorageGroup, false)
		return t, nil
	}
	episodes, err := s.deps.Catalog.Episodes(ctx, title.ID)
	if err != nil && !errors.Is(err, catalogapi.ErrNotFound) {
		return StorageTitle{}, err
	}
	monitored := map[int]bool{}
	for _, e := range episodes {
		monitored[e.Season] = monitored[e.Season] || e.Monitored
	}
	bySeason := map[int][]storedFile{}
	for _, f := range files {
		bySeason[seasonOf(f)] = append(bySeason[seasonOf(f)], f)
	}
	for _, season := range slices.Sorted(maps.Keys(bySeason)) {
		g := groupOf(bySeason[season], watch)
		g.Season = &season
		g.Monitored = title.Monitored && monitored[season]
		g.Kept = t.Kept || kept[keepKey{Title: title.ID, Season: season}]
		g.Reasons = rules.reasons(g, true)
		t.Seasons = append(t.Seasons, g)
	}
	return t, nil
}

// seasonOf is the season of a file's first episode; a series file always has one.
func seasonOf(f storedFile) int {
	if len(f.Episodes) == 0 {
		return 0
	}
	return f.Episodes[0].Season
}

func groupOf(files []storedFile, watch map[domain.MediaFileID][]watchRow) StorageGroup {
	g := StorageGroup{Files: make([]domain.MediaFileID, 0, len(files))}
	viewers := map[string]bool{}
	episodes, watched := map[domain.EpisodeID]bool{}, map[domain.EpisodeID]bool{}
	for _, f := range files {
		g.Files = append(g.Files, f.ID)
		g.Size += f.Size
		g.Duration += f.MediaInfo.Duration
		if f.ImportedAt.After(g.ImportedAt) {
			g.ImportedAt = f.ImportedAt
		}
		played := false
		for _, row := range watch[f.ID] {
			g.Watch.Started = true
			g.Watch.Plays += row.PlayCount
			viewers[row.UserID] = true
			played = played || row.Played
			g.Watch.Undated = g.Watch.Undated || row.LastPlayedAt == nil
			if row.LastPlayedAt != nil && (g.Watch.LastPlayedAt == nil || row.LastPlayedAt.After(*g.Watch.LastPlayedAt)) {
				g.Watch.LastPlayedAt = row.LastPlayedAt
			}
		}
		for _, ref := range f.Episodes {
			episodes[ref.Episode] = true
			if played {
				watched[ref.Episode] = true
			}
		}
	}
	g.Watch.Viewers = len(viewers)
	g.Episodes, g.EpisodesWatched = len(episodes), len(watched)
	return g
}

type suggestionRules struct {
	StorageThresholds
	trusted bool
	now     time.Time
}

// olderThan is false for an unknown time: a video marked played without a date may have been played today.
func (r suggestionRules) olderThan(t *time.Time, days int) bool {
	return t != nil && r.now.Sub(*t) >= time.Duration(days)*day
}

func (r suggestionRules) idleFor(w Watch, days int) bool {
	return !w.Undated && r.olderThan(w.LastPlayedAt, days)
}

func (r suggestionRules) reasons(g StorageGroup, season bool) []SuggestionReason {
	reasons := []SuggestionReason{}
	if r.trusted {
		if r.NeverWatchedDays > 0 && !g.Watch.Started && r.olderThan(&g.ImportedAt, r.NeverWatchedDays) {
			reasons = append(reasons, ReasonNeverWatched)
		}
		if r.StaleDays > 0 && g.Watch.Started && r.idleFor(g.Watch, r.StaleDays) {
			reasons = append(reasons, ReasonStale)
		}
		finished := g.Episodes > 0 && g.EpisodesWatched == g.Episodes
		if season && r.FinishedSeasonDays > 0 && finished && r.idleFor(g.Watch, r.FinishedSeasonDays) {
			reasons = append(reasons, ReasonFinishedSeason)
		}
	}
	hours := g.Duration.Hours()
	if r.LargeGBPerHour > 0 && hours > 0 && float64(g.Size)/bytesPerGB/hours > r.LargeGBPerHour {
		reasons = append(reasons, ReasonLarge)
	}
	return reasons
}

// disks groups the root folders by filesystem.
func (s *Service) disks(ctx context.Context, files []storedFile) ([]StorageDisk, error) {
	roots, err := s.deps.Repo.RootFolders(ctx)
	if err != nil {
		return nil, err
	}
	sizes := map[string]int64{}
	for _, f := range files {
		sizes[f.RootFolderID] += f.Size
	}
	var disks []StorageDisk
	byDevice := map[uint64]int{}
	for _, root := range roots {
		i, seen := byDevice[root.Device]
		if !seen {
			i = len(disks)
			byDevice[root.Device] = i
			disk := StorageDisk{}
			usage, err := s.deps.Disks.Usage(root.Path)
			if err != nil {
				disk.Error = err.Error()
			}
			disk.Usage = usage
			disks = append(disks, disk)
		}
		disks[i].Paths = append(disks[i].Paths, root.Path)
		disks[i].Magpie += sizes[root.ID]
	}
	return disks, nil
}

// DeleteFiles removes files from disk, then their records, publishing FileDeleted{REMOVED} for each, and
// asks Jellyfin to rescan their folders once. It stops at the first file it can't delete.
func (s *Service) DeleteFiles(ctx context.Context, ids []domain.MediaFileID) error {
	paths := make([]string, 0, len(ids))
	defer func() { s.refreshFolders(ctx, paths) }()
	for _, id := range ids {
		f, err := s.deps.Repo.File(ctx, id)
		if err != nil {
			return err
		}
		if err := s.removeFiles([]string{f.Path}); err != nil {
			return err
		}
		err = s.deps.DB.Write(ctx, func(ctx context.Context) error { return s.forgetFile(ctx, f, api.DeleteRemoved) })
		if err != nil {
			return err
		}
		paths = append(paths, f.Path)
	}
	return nil
}

// SetKept hides the scope from the suggestions, or shows it again. It changes only the scope's seasons:
// to show some seasons of a kept series again, it keeps the series' other seasons one by one.
// ErrInvalidScope for an empty series scope.
func (s *Service) SetKept(ctx context.Context, scope domain.StorageScope, kept bool) error {
	title, err := s.deps.Catalog.Title(ctx, scope.Title)
	if err != nil {
		return err
	}
	if err := scope.Validate(title.Kind); err != nil {
		return err
	}
	now := s.now().UTC()
	if scope.Whole() {
		return s.deps.DB.Write(ctx, func(ctx context.Context) error {
			if !kept {
				if err := clearKeeps(s.deps.DB.Conn(ctx), scope.Title); err != nil {
					return err
				}
			}
			return setKeep(s.deps.DB.Conn(ctx), keepKey{Title: scope.Title, Season: wholeTitle}, kept, now)
		})
	}
	others, err := s.otherSeasons(ctx, scope)
	if err != nil {
		return err
	}
	return s.deps.DB.Write(ctx, func(ctx context.Context) error {
		seriesKept, err := isKept(s.deps.DB.Conn(ctx), keepKey{Title: scope.Title, Season: wholeTitle})
		if err != nil {
			return err
		}
		if !kept && seriesKept {
			if err := setKeep(s.deps.DB.Conn(ctx), keepKey{Title: scope.Title, Season: wholeTitle}, false, now); err != nil {
				return err
			}
			for _, season := range others {
				if err := setKeep(s.deps.DB.Conn(ctx), keepKey{Title: scope.Title, Season: season}, true, now); err != nil {
					return err
				}
			}
		}
		for _, season := range scope.Seasons {
			if err := setKeep(s.deps.DB.Conn(ctx), keepKey{Title: scope.Title, Season: season}, kept, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// otherSeasons lists the series' seasons, from Catalog and from its files, that are not in the scope.
func (s *Service) otherSeasons(ctx context.Context, scope domain.StorageScope) ([]int, error) {
	seasons := map[int]bool{}
	episodes, err := s.deps.Catalog.Episodes(ctx, scope.Title)
	if err != nil && !errors.Is(err, catalogapi.ErrNotFound) {
		return nil, err
	}
	for _, e := range episodes {
		seasons[e.Season] = true
	}
	files, err := s.deps.Repo.files(ctx, keepTitle, scope.Title)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		seasons[seasonOf(f)] = true
	}
	for _, season := range scope.Seasons {
		delete(seasons, season)
	}
	return slices.Sorted(maps.Keys(seasons)), nil
}

func (s *Service) StorageThresholds(ctx context.Context) (StorageThresholds, error) {
	return storageThresholdsKey.Get(ctx, s.deps.Store)
}

func (s *Service) SetStorageThresholds(ctx context.Context, t StorageThresholds) (StorageThresholds, error) {
	if err := storageThresholdsKey.Set(ctx, s.deps.Store, t); err != nil {
		return StorageThresholds{}, err
	}
	return t, nil
}

// watchSyncTask copies Jellyfin's play history.
type watchSyncTask struct{}

func (watchSyncTask) Config() backlite.QueueConfig {
	return backlite.QueueConfig{Name: watchSyncQueueName, MaxAttempts: importQueueAttempts, Backoff: importQueueBackoff}
}

func newWatchSyncQueue(s *Service) backlite.Queue {
	return backlite.NewQueue(func(ctx context.Context, _ watchSyncTask) error { return s.SyncWatchHistory(ctx) })
}

func newWatchSyncPeriodic() jobs.Periodic {
	return jobs.Periodic{
		Name: watchSyncQueueName,
		Schedule: func(context.Context) (jobs.Schedule, error) {
			return jobs.Every(watchSyncInterval), nil
		},
		Task: func() backlite.Task { return watchSyncTask{} },
	}
}

// StartWatchSync queues a copy of Jellyfin's play history unless one is running.
func (s *Service) StartWatchSync(ctx context.Context) (WatchSync, error) {
	now := s.now().UTC()
	var state WatchSync
	err := s.deps.DB.Write(ctx, func(ctx context.Context) error {
		var err error
		state, err = watchSyncKey.GetTx(s.deps.DB.Conn(ctx))
		if err != nil {
			return err
		}
		if state.Running && state.StartedAt != nil && now.Sub(*state.StartedAt) < watchSyncStaleAfter {
			return nil
		}
		state.Running, state.StartedAt = true, &now
		if err := watchSyncKey.SetTx(ctx, state); err != nil {
			return err
		}
		return s.deps.Jobs.EnqueueTx(ctx, watchSyncTask{})
	})
	return state, err
}

// SyncWatchHistory replaces the stored play history with Jellyfin's, matching videos to files by path.
// A Jellyfin failure is kept on the sync state for the storage page rather than retried.
// One sync runs at a time: a scheduled and a manual sync that overlap run once.
func (s *Service) SyncWatchHistory(ctx context.Context) error {
	if !s.watchSync.TryLock() {
		return nil
	}
	defer s.watchSync.Unlock()
	state, err := s.claimWatchSync(ctx)
	if err != nil {
		return err
	}
	state.Running = false
	if err := s.copyWatchHistory(ctx, state); err != nil {
		if released := watchSyncKey.Set(context.WithoutCancel(ctx), s.deps.Store, state); released != nil {
			slog.WarnContext(ctx, "library: couldn't mark the watch sync stopped", "error", released)
		}
		return err
	}
	return nil
}

// claimWatchSync shows the sync as running, whether a person or the schedule started it.
func (s *Service) claimWatchSync(ctx context.Context) (WatchSync, error) {
	now := s.now().UTC()
	var state WatchSync
	err := s.deps.DB.Write(ctx, func(ctx context.Context) error {
		var err error
		if state, err = watchSyncKey.GetTx(s.deps.DB.Conn(ctx)); err != nil {
			return err
		}
		state.Running, state.StartedAt = true, &now
		return watchSyncKey.SetTx(ctx, state)
	})
	return state, err
}

func (s *Service) copyWatchHistory(ctx context.Context, state WatchSync) error {
	plays, err := s.deps.Jellyfin.PlayHistory(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		slog.WarnContext(ctx, "library: couldn't read Jellyfin's play history", "error", err)
		state.Error = err.Error()
		return watchSyncKey.Set(ctx, s.deps.Store, state)
	}
	files, err := s.deps.Repo.filePaths(ctx)
	if err != nil {
		return err
	}
	cleaned := make(map[string]domain.MediaFileID, len(files))
	for path, id := range files {
		cleaned[filepath.Clean(path)] = id
	}
	rows := map[watchKey]watchRow{}
	played, matched := map[string]bool{}, map[string]bool{}
	for _, p := range plays {
		path := filepath.Clean(p.Path)
		played[path] = true
		id, ok := cleaned[path]
		if !ok {
			continue
		}
		matched[path] = true
		key := watchKey{file: id, user: p.User}
		rows[key] = rows[key].merge(watchRow{
			MediaFileID: id, UserID: p.User, Played: p.Played, PlayCount: p.PlayCount, LastPlayedAt: p.LastPlayedAt,
		})
	}
	now := s.now().UTC()
	state.SyncedAt, state.Error = &now, ""
	state.PlayedPaths, state.MatchedPaths = len(played), len(matched)
	return s.deps.DB.Write(ctx, func(ctx context.Context) error {
		if err := replaceWatchHistory(s.deps.DB.Conn(ctx), slices.Collect(maps.Values(rows))); err != nil {
			return err
		}
		return watchSyncKey.SetTx(ctx, state)
	})
}

type watchKey struct {
	file domain.MediaFileID
	user string
}

// merge combines two Jellyfin items with the same file, as when two libraries hold one folder. An undated
// play stays undated: it may be newer than the dated one.
func (w watchRow) merge(other watchRow) watchRow {
	if w.MediaFileID == "" {
		return other
	}
	w.Played = w.Played || other.Played
	w.PlayCount = max(w.PlayCount, other.PlayCount)
	switch {
	case w.LastPlayedAt == nil || other.LastPlayedAt == nil:
		w.LastPlayedAt = nil
	case other.LastPlayedAt.After(*w.LastPlayedAt):
		w.LastPlayedAt = other.LastPlayedAt
	}
	return w
}
