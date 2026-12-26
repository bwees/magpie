package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
	"github.com/oklog/ulid/v2"
)

// seasonPolicy says whether a season Catalog has no row for yet starts monitored.
type seasonPolicy func(number int) bool

func regularSeason(number int) bool { return number != domain.SpecialsSeason }

func noSeason(int) bool { return false }

// requestedSeasons is what a request monitors: every season but specials, or the chosen ones.
func requestedSeasons(req events.RequestApproved) seasonPolicy {
	if req.Scope == domain.ScopeAllSeasons {
		return regularSeason
	}
	return func(number int) bool { return slices.Contains(req.Seasons, number) }
}

// futureSeasons is how seasons that appear on a refresh start.
func futureSeasons(row models.TitleRow) seasonPolicy {
	if row.MonitorFutureSeasons {
		return regularSeason
	}
	return noSeason
}

// seriesSnapshot is what TMDB says about a series, fetched before the write transaction.
type seriesSnapshot struct {
	series  clients.TmdbSeries
	seasons []clients.TmdbSeason
	// groupID is the episode group in use; "" when none is selected or TMDB no longer has it.
	groupID string
	group   *clients.TmdbEpisodeGroup
}

func (s *CatalogService) fetchSeries(ctx context.Context, id domain.TmdbID, groupID, lang string) (seriesSnapshot, error) {
	series, err := s.tmdb.Series(ctx, id, lang)
	if err != nil {
		return seriesSnapshot{}, err
	}
	snap := seriesSnapshot{series: series}
	for _, summary := range series.Seasons {
		season, err := s.tmdb.Season(ctx, id, summary.Number, lang)
		if err != nil {
			return seriesSnapshot{}, fmt.Errorf("season %d: %w", summary.Number, err)
		}
		snap.seasons = append(snap.seasons, season)
	}
	if groupID == "" {
		return snap, nil
	}
	group, err := s.tmdb.EpisodeGroup(ctx, groupID)
	if errors.Is(err, clients.ErrTmdbNotFound) {
		slog.WarnContext(ctx, "TMDB dropped the selected episode group; using aired order", "series", id, "group", groupID)
		return snap, nil
	}
	if err != nil {
		return seriesSnapshot{}, err
	}
	snap.groupID, snap.group = groupID, &group
	return snap, nil
}

// seriesUpdate says how applySeries treats episodes and seasons it hasn't seen before.
type seriesUpdate struct {
	newSeason seasonPolicy
	// releaseAired marks new episodes that have already aired as released; otherwise the release clock does.
	releaseAired bool
}

// seriesChanges is what applySeries changed.
type seriesChanges struct {
	// episodes are all the series' episodes in the current numbering.
	episodes   []models.EpisodeRow
	added      []models.EpisodeRow
	moves      []events.EpisodeMove
	unreleased []domain.EpisodeID
}

func (s *CatalogService) publishUnreleased(ctx context.Context, title domain.TitleID, changes seriesChanges) error {
	if len(changes.unreleased) == 0 {
		return nil
	}
	return s.publish(ctx, events.EpisodesUnreleased{Title: title, Episodes: changes.unreleased})
}

func (c seriesChanges) monitored() []domain.EpisodeID {
	ids := []domain.EpisodeID{}
	for _, e := range c.episodes {
		if e.Monitored {
			ids = append(ids, domain.EpisodeID(e.ID))
		}
	}
	return ids
}

func (c seriesChanges) anyReleased() bool {
	return slices.ContainsFunc(c.episodes, func(e models.EpisodeRow) bool { return e.Released })
}

func (c seriesChanges) announced() []domain.EpisodeRef {
	refs := make([]domain.EpisodeRef, 0, len(c.added))
	for _, e := range c.added {
		refs = append(refs, domain.EpisodeRef{Episode: domain.EpisodeID(e.ID), Season: e.SeasonNumber, Number: e.EpisodeNumber})
	}
	return refs
}

// applySeries merges TMDB's episodes into the stored ones and renumbers them for the snapshot's group. New
// episodes take their season's monitoring. When numbering moved, seasons are rebuilt and a season is
// monitored when any of its episodes is.
func (s *CatalogService) applySeries(ctx context.Context, row models.TitleRow, snap seriesSnapshot, update seriesUpdate) (seriesChanges, error) {
	id := domain.TitleID(row.ID)
	episodes, err := s.catalog.TitleEpisodes(ctx, id)
	if err != nil {
		return seriesChanges{}, err
	}
	before := map[string]domain.EpisodeNumber{}
	index := map[int64]int{}
	for i, e := range episodes {
		before[e.ID] = e.Number()
		index[e.TmdbEpisodeID] = i
	}
	now := s.clock.Now()
	changes := seriesChanges{moves: []events.EpisodeMove{}}
	for _, season := range snap.seasons {
		for _, tmdb := range season.Episodes {
			if i, ok := index[int64(tmdb.ID)]; ok {
				if applyEpisode(&episodes[i], tmdb, now) {
					changes.unreleased = append(changes.unreleased, domain.EpisodeID(episodes[i].ID))
				}
				continue
			}
			fresh := models.EpisodeRow{ID: string(domain.NewID[domain.EpisodeID]()), TitleID: row.ID, TmdbEpisodeID: int64(tmdb.ID)}
			applyEpisode(&fresh, tmdb, now)
			index[fresh.TmdbEpisodeID] = len(episodes)
			episodes = append(episodes, fresh)
		}
	}
	renumber(episodes, snap.group)
	slices.SortFunc(episodes, byCurrentOrder)

	seasons, err := s.catalog.SeasonRows(ctx, id)
	if err != nil {
		return seriesChanges{}, err
	}
	stored := map[int]models.SeasonRow{}
	for _, season := range seasons {
		stored[season.Number] = season
	}
	seasonMonitored := func(number int) bool {
		if season, ok := stored[number]; ok {
			return season.Monitored
		}
		return update.newSeason(number)
	}

	for i := range episodes {
		e := &episodes[i]
		from, existed := before[e.ID]
		switch {
		case !existed:
			e.Monitored = seasonMonitored(e.SeasonNumber)
			if update.releaseAired && airedBy(e.AirDate, now) {
				e.Released, e.ReleasedAt = true, Ptr(now.UTC())
			}
			changes.added = append(changes.added, *e)
		case from != e.Number():
			changes.moves = append(changes.moves, events.EpisodeMove{
				Episode:    domain.EpisodeID(e.ID),
				FromSeason: from.Season, FromNo: from.Number,
				ToSeason: e.SeasonNumber, ToNo: e.EpisodeNumber,
			})
		}
	}
	if err := s.catalog.SaveEpisodes(ctx, episodes); err != nil {
		return seriesChanges{}, err
	}
	changes.episodes = episodes

	rebuilt := len(changes.moves) > 0
	monitoredIn := map[int]bool{}
	for _, e := range episodes {
		monitoredIn[e.SeasonNumber] = monitoredIn[e.SeasonNumber] || e.Monitored
	}
	numbers := slices.Collect(maps.Keys(monitoredIn))
	if snap.group == nil {
		for _, summary := range snap.series.Seasons {
			numbers = append(numbers, summary.Number)
		}
	}
	if !rebuilt {
		numbers = slices.AppendSeq(numbers, maps.Keys(stored))
	}
	slices.Sort(numbers)
	rows := make([]models.SeasonRow, 0, len(numbers))
	for _, number := range slices.Compact(numbers) {
		season, ok := stored[number]
		if !ok {
			season = models.SeasonRow{ID: newSeasonID(), TitleID: row.ID, Number: number, Monitored: seasonMonitored(number)}
		}
		if anyMonitored, hasEpisodes := monitoredIn[number]; rebuilt && hasEpisodes {
			season.Monitored = anyMonitored
		}
		rows = append(rows, season)
	}
	return changes, s.catalog.ReplaceSeasons(ctx, id, rows)
}

func newSeasonID() string {
	return ulid.Make().String()
}

// applyEpisode copies TMDB's metadata and reports whether it unreleased the episode. A released episode
// whose air date moves into the future goes back to unreleased, so the release clock releases it again on
// the new date.
func applyEpisode(row *models.EpisodeRow, e clients.TmdbEpisode, now time.Time) bool {
	row.AiredSeason, row.AiredNumber = e.Season, e.Number
	row.Name = e.Name
	row.AirDate = domain.UTC(e.AirDate)
	row.RuntimeMinutes = e.RuntimeMinutes
	if row.Released && row.AirDate != nil && !airedBy(row.AirDate, now) {
		row.Released, row.ReleasedAt = false, nil
		return true
	}
	return false
}

// applySeriesMeta copies TMDB's series metadata onto a row.
func applySeriesMeta(row *models.TitleRow, series clients.TmdbSeries, now time.Time) error {
	aliases, err := repositories.EncodeAliases(series.AlternativeTitles)
	if err != nil {
		return err
	}
	row.Aliases = aliases
	row.Name = series.Name
	row.OriginalName = series.OriginalName
	row.Overview = series.Overview
	row.OriginalLanguage = string(series.OriginalLanguage)
	row.RuntimeMinutes = series.EpisodeRuntimeMinutes
	if series.FirstAirDate != nil {
		row.Year = series.FirstAirDate.Year()
	}
	row.SeriesStatus = domain.SeriesStatusContinuing
	if series.Ended {
		row.SeriesStatus = domain.SeriesStatusEnded
	}
	if series.External.Imdb != nil || series.External.Tvdb != nil {
		row.ImdbID, row.TvdbID, row.ExternalIDSource = series.External.Imdb, series.External.Tvdb, repositories.ExternalIDSourceTMDB
	}
	row.MetadataRefreshedAt = now
	return nil
}

// addRequestedSeries fetches a requested series from TMDB, stores it with the request's profile and
// monitoring, and publishes TitleAdded.
func (s *CatalogService) addRequestedSeries(ctx context.Context, req events.RequestApproved) error {
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	snap, err := s.fetchSeries(ctx, req.Tmdb, "", meta.Language)
	if err != nil {
		return err
	}

	var added *domain.TitleID
	err = s.db.Write(ctx, func(ctx context.Context) error {
		existing, err := s.catalog.TitleByTmdbRow(ctx, domain.MediaKindSeries, req.Tmdb)
		if err == nil {
			return s.monitorForRequest(ctx, existing, req)
		}
		if !errors.Is(err, apperr.ErrNotFound) {
			return err
		}

		row := s.newSeriesRow(req.Tmdb)
		row.ProfileID = string(req.Profile)
		row.Monitored = true
		row.MonitorFutureSeasons = req.Scope == domain.ScopeAllSeasons
		row.Origin = string(domain.OriginRequest)
		row.RequestedBy = Ptr(string(req.User))
		row.RequestID = Ptr(string(req.Request))
		row, changes, err := s.createSeries(ctx, row, snap, requestedSeasons(req))
		if err != nil {
			return err
		}
		added = Ptr(domain.TitleID(row.ID))
		return s.publish(ctx, events.TitleAdded{
			Title:       domain.TitleID(row.ID),
			Kind:        domain.MediaKindSeries,
			External:    domain.ExternalIDs{Tmdb: req.Tmdb, Tvdb: row.TvdbID, Imdb: row.ImdbID},
			Profile:     req.Profile,
			Monitored:   changes.monitored(),
			Released:    row.Released,
			RequestedBy: Ptr(req.User),
			RequestID:   Ptr(req.Request),
			Origin:      domain.OriginRequest,
		})
	})
	if err != nil || added == nil {
		return err
	}
	if err := s.cacheImages(ctx, *added, snap.series.Images); err != nil {
		slog.WarnContext(ctx, "caching title images failed; the refresh job retries", "title", *added, "error", err)
	}
	return nil
}

// newSeriesRow is a series row not yet stored; createSeries fills in TMDB's metadata.
func (s *CatalogService) newSeriesRow(tmdb domain.TmdbID) models.TitleRow {
	return models.TitleRow{
		ID:               string(domain.NewID[domain.TitleID]()),
		Kind:             string(domain.MediaKindSeries),
		TmdbID:           int64(tmdb),
		ExternalIDSource: repositories.ExternalIDSourceTMDB,
		AddedAt:          s.clock.Now().UTC(),
	}
}

// createSeries stores a new series with TMDB's metadata and episodes. Seasons the policy picks start
// monitored, and episodes that have aired are released at once.
func (s *CatalogService) createSeries(ctx context.Context, row models.TitleRow, snap seriesSnapshot, policy seasonPolicy) (models.TitleRow, seriesChanges, error) {
	now := s.clock.Now().UTC()
	if err := applySeriesMeta(&row, snap.series, now); err != nil {
		return models.TitleRow{}, seriesChanges{}, err
	}
	if err := s.catalog.CreateTitle(ctx, row); err != nil {
		return models.TitleRow{}, seriesChanges{}, err
	}
	changes, err := s.applySeries(ctx, row, snap, seriesUpdate{newSeason: policy, releaseAired: true})
	if err != nil {
		return models.TitleRow{}, seriesChanges{}, err
	}
	if changes.anyReleased() {
		row.Released, row.ReleasedAt = true, &now
		if err := s.catalog.SaveTitle(ctx, row); err != nil {
			return models.TitleRow{}, seriesChanges{}, err
		}
	}
	return row, changes, nil
}

// monitorSeriesForRequest monitors the requested seasons of a tracked series and their episodes.
func (s *CatalogService) monitorSeriesForRequest(ctx context.Context, row models.TitleRow, req events.RequestApproved) error {
	id := domain.TitleID(row.ID)
	wanted := requestedSeasons(req)
	seasons, err := s.catalog.SeasonRows(ctx, id)
	if err != nil {
		return err
	}
	for _, season := range seasons {
		if wanted(season.Number) && !season.Monitored {
			season.Monitored = true
			if err := s.catalog.SaveSeason(ctx, season); err != nil {
				return err
			}
		}
	}
	episodes, err := s.catalog.TitleEpisodes(ctx, id)
	if err != nil {
		return err
	}
	added := []domain.EpisodeID{}
	for i := range episodes {
		e := &episodes[i]
		newlyMonitored := wanted(e.SeasonNumber) && !e.Monitored
		e.Monitored = e.Monitored || newlyMonitored
		if newlyMonitored || (e.Monitored && !row.Monitored) {
			added = append(added, domain.EpisodeID(e.ID))
		}
	}
	if err := s.catalog.SaveEpisodes(ctx, episodes); err != nil {
		return err
	}
	row.Monitored = true
	row.MonitorFutureSeasons = row.MonitorFutureSeasons || req.Scope == domain.ScopeAllSeasons
	if err := s.catalog.SaveTitle(ctx, row); err != nil {
		return err
	}
	return s.publish(ctx, events.MonitoringChanged{
		Title:     id,
		Added:     added,
		Removed:   []domain.EpisodeID{},
		RequestID: Ptr(req.Request),
	})
}

// refreshSeries re-reads a series, its seasons and its episode group from TMDB. New episodes publish
// EpisodesAnnounced; episodes whose numbering moved publish EpisodeGroupChanged.
func (s *CatalogService) refreshSeries(ctx context.Context, row models.TitleRow) error {
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	snap, err := s.fetchSeries(ctx, domain.TmdbID(row.TmdbID), row.EpisodeGroupID, meta.Language)
	if err != nil {
		return err
	}
	id := domain.TitleID(row.ID)
	err = s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.catalog.TitleRow(ctx, id)
		if err != nil {
			return err
		}
		if err := applySeriesMeta(&current, snap.series, s.clock.Now().UTC()); err != nil {
			return err
		}
		groupDropped := current.EpisodeGroupID != snap.groupID
		current.EpisodeGroupID = snap.groupID
		if err := s.catalog.SaveTitle(ctx, current); err != nil {
			return err
		}
		changes, err := s.applySeries(ctx, current, snap, seriesUpdate{newSeason: futureSeasons(current)})
		if err != nil {
			return err
		}
		if err := s.publishUnreleased(ctx, id, changes); err != nil {
			return err
		}
		if len(changes.moves) > 0 || groupDropped {
			if err := s.publish(ctx, events.EpisodeGroupChanged{Title: id, GroupID: snap.groupID, Moves: changes.moves}); err != nil {
				return err
			}
		}
		if len(changes.added) == 0 {
			return nil
		}
		return s.publish(ctx, events.EpisodesAnnounced{Title: id, Episodes: changes.announced()})
	})
	if err != nil {
		return err
	}
	return s.cacheImages(ctx, id, snap.series.Images)
}

// EpisodeGroups lists the episode groups TMDB has for a series.
func (s *CatalogService) EpisodeGroups(ctx context.Context, id domain.TitleID) ([]clients.TmdbEpisodeGroupSummary, error) {
	row, err := s.seriesRow(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.tmdb.EpisodeGroups(ctx, domain.TmdbID(row.TmdbID))
}

// SelectEpisodeGroup renumbers a series by a TMDB episode group, or by aired order for "", and publishes
// EpisodeGroupChanged with every episode that moved. Monitoring stays with each episode.
func (s *CatalogService) SelectEpisodeGroup(ctx context.Context, id domain.TitleID, groupID string) (TitleView, error) {
	row, err := s.seriesRow(ctx, id)
	if err != nil {
		return TitleView{}, err
	}
	snap := seriesSnapshot{groupID: groupID}
	if groupID != "" {
		group, err := s.listedGroup(ctx, domain.TmdbID(row.TmdbID), groupID)
		if err != nil {
			return TitleView{}, err
		}
		snap.group = &group
	}
	var view TitleView
	err = s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.catalog.TitleRow(ctx, id)
		if err != nil {
			return err
		}
		if current.EpisodeGroupID != groupID {
			current.EpisodeGroupID = groupID
			if err := s.catalog.SaveTitle(ctx, current); err != nil {
				return err
			}
			changes, err := s.applySeries(ctx, current, snap, seriesUpdate{newSeason: futureSeasons(current)})
			if err != nil {
				return err
			}
			if err := s.publishUnreleased(ctx, id, changes); err != nil {
				return err
			}
			if err := s.publish(ctx, events.EpisodeGroupChanged{Title: id, GroupID: groupID, Moves: changes.moves}); err != nil {
				return err
			}
		}
		view, err = s.view(ctx, id)
		return err
	})
	return view, err
}

func (s *CatalogService) listedGroup(ctx context.Context, series domain.TmdbID, groupID string) (clients.TmdbEpisodeGroup, error) {
	listed, err := s.tmdb.EpisodeGroups(ctx, series)
	if err != nil {
		return clients.TmdbEpisodeGroup{}, err
	}
	if !slices.ContainsFunc(listed, func(g clients.TmdbEpisodeGroupSummary) bool { return g.ID == groupID }) {
		return clients.TmdbEpisodeGroup{}, domain.ErrUnknownEpisodeGroup
	}
	return s.tmdb.EpisodeGroup(ctx, groupID)
}

func (s *CatalogService) seriesRow(ctx context.Context, id domain.TitleID) (models.TitleRow, error) {
	row, err := s.catalog.TitleRow(ctx, id)
	if err != nil {
		return models.TitleRow{}, err
	}
	if domain.MediaKind(row.Kind) != domain.MediaKindSeries {
		return models.TitleRow{}, domain.ErrNotASeries
	}
	return row, nil
}

// SetSeasonMonitored sets a season's flag and every episode in it, publishing the episodes that changed.
func (s *CatalogService) SetSeasonMonitored(ctx context.Context, id domain.TitleID, number int, monitored bool) (TitleView, error) {
	return s.setSeasonsMonitored(ctx, id, []int{number}, monitored)
}

// SetScopeMonitored sets the monitoring of a storage scope: a movie, some seasons, or the whole series.
// Only an explicit whole-series scope changes the series' own flag.
func (s *CatalogService) SetScopeMonitored(ctx context.Context, scope domain.StorageScope, monitored bool) (TitleView, error) {
	title, err := s.catalog.Title(ctx, scope.Title)
	if err != nil {
		return TitleView{}, err
	}
	if err := scope.Validate(title.Kind); err != nil {
		return TitleView{}, err
	}
	if scope.Whole() {
		return s.UpdateTitle(ctx, scope.Title, TitleUpdate{Monitored: &monitored})
	}
	return s.setSeasonsMonitored(ctx, scope.Title, scope.Seasons, monitored)
}

func (s *CatalogService) setSeasonsMonitored(ctx context.Context, id domain.TitleID, numbers []int, monitored bool) (TitleView, error) {
	return s.changeMonitoring(ctx, id, func(ctx context.Context) (func(models.EpisodeRow) bool, error) {
		for _, number := range numbers {
			season, err := s.catalog.Season(ctx, id, number)
			if err != nil {
				return nil, err
			}
			season.Monitored = monitored
			if err := s.catalog.SaveSeason(ctx, season); err != nil {
				return nil, err
			}
		}
		return func(e models.EpisodeRow) bool { return slices.Contains(numbers, e.SeasonNumber) }, nil
	}, monitored)
}

// SetEpisodeMonitored sets one episode's flag. Its season's flag stays as it is.
func (s *CatalogService) SetEpisodeMonitored(ctx context.Context, id domain.TitleID, episode domain.EpisodeID, monitored bool) (TitleView, error) {
	return s.changeMonitoring(ctx, id, func(ctx context.Context) (func(models.EpisodeRow) bool, error) {
		if _, err := s.catalog.EpisodeRow(ctx, id, episode); err != nil {
			return nil, err
		}
		return func(e models.EpisodeRow) bool { return e.ID == string(episode) }, nil
	}, monitored)
}

// changeMonitoring sets monitored on the episodes pick selects and publishes MonitoringChanged for the
// ones whose flag changed.
func (s *CatalogService) changeMonitoring(ctx context.Context, id domain.TitleID, pick func(ctx context.Context) (func(models.EpisodeRow) bool, error), monitored bool) (TitleView, error) {
	var view TitleView
	err := s.db.Write(ctx, func(ctx context.Context) error {
		if _, err := s.seriesRow(ctx, id); err != nil {
			return err
		}
		selected, err := pick(ctx)
		if err != nil {
			return err
		}
		if err := s.setEpisodesMonitored(ctx, id, selected, monitored); err != nil {
			return err
		}
		view, err = s.view(ctx, id)
		return err
	})
	return view, err
}

func (s *CatalogService) setEpisodesMonitored(ctx context.Context, id domain.TitleID, selected func(models.EpisodeRow) bool, monitored bool) error {
	episodes, err := s.catalog.TitleEpisodes(ctx, id)
	if err != nil {
		return err
	}
	var changed []models.EpisodeRow
	changedIDs := []domain.EpisodeID{}
	for _, e := range episodes {
		if selected(e) && e.Monitored != monitored {
			e.Monitored = monitored
			changed = append(changed, e)
			changedIDs = append(changedIDs, domain.EpisodeID(e.ID))
		}
	}
	if err := s.catalog.SaveEpisodes(ctx, changed); err != nil || len(changed) == 0 {
		return err
	}
	event := events.MonitoringChanged{Title: id, Added: []domain.EpisodeID{}, Removed: []domain.EpisodeID{}}
	if monitored {
		event.Added = changedIDs
	} else {
		event.Removed = changedIDs
	}
	return s.publish(ctx, event)
}

// UnmonitorFile stops upgrades for what a file held: its episodes, or the movie.
func (s *CatalogService) UnmonitorFile(ctx context.Context, deleted events.FileDeleted) error {
	if len(deleted.Episodes) == 0 {
		return s.updateTitle(ctx, deleted.Title, TitleUpdate{Monitored: Ptr(false)})
	}
	return s.setEpisodesMonitored(ctx, deleted.Title, func(e models.EpisodeRow) bool {
		return slices.ContainsFunc(deleted.Episodes, func(ref domain.EpisodeRef) bool { return string(ref.Episode) == e.ID })
	}, false)
}

// seriesMonitoringChanged is the event for turning a whole series on or off: its monitored episodes start
// or stop being wanted.
func (s *CatalogService) seriesMonitoringChanged(ctx context.Context, row models.TitleRow) (events.MonitoringChanged, error) {
	episodes, err := s.catalog.TitleEpisodes(ctx, domain.TitleID(row.ID))
	if err != nil {
		return events.MonitoringChanged{}, err
	}
	ids := seriesChanges{episodes: episodes}.monitored()
	event := events.MonitoringChanged{Title: domain.TitleID(row.ID), Added: []domain.EpisodeID{}, Removed: []domain.EpisodeID{}}
	if row.Monitored {
		event.Added = ids
	} else {
		event.Removed = ids
	}
	return event, nil
}

// releaseEpisodes marks episodes that have aired as released and returns one WantedReleased per monitored
// series for its monitored ones. A series is released once any episode is.
func (s *CatalogService) releaseEpisodes(ctx context.Context, now time.Time) ([]events.WantedReleased, error) {
	rows, err := s.catalog.AiredUnreleased(ctx)
	if err != nil {
		return nil, err
	}
	var titles []domain.TitleID
	released := map[domain.TitleID][]domain.EpisodeID{}
	for _, row := range rows {
		if !airedBy(row.AirDate, now) {
			continue
		}
		row.Released, row.ReleasedAt = true, Ptr(now.UTC())
		if err := s.catalog.SaveEpisodes(ctx, []models.EpisodeRow{row}); err != nil {
			return nil, err
		}
		title := domain.TitleID(row.TitleID)
		if _, seen := released[title]; !seen {
			titles = append(titles, title)
			released[title] = []domain.EpisodeID{}
		}
		if row.Monitored {
			released[title] = append(released[title], domain.EpisodeID(row.ID))
		}
	}
	var messages []events.WantedReleased
	for _, id := range titles {
		row, err := s.catalog.TitleRow(ctx, id)
		if err != nil {
			return nil, err
		}
		if !row.Released {
			row.Released, row.ReleasedAt = true, Ptr(now.UTC())
			if err := s.catalog.SaveTitle(ctx, row); err != nil {
				return nil, err
			}
		}
		if row.Monitored && len(released[id]) > 0 {
			messages = append(messages, events.WantedReleased{Title: id, Episodes: released[id]})
		}
	}
	return messages, nil
}
