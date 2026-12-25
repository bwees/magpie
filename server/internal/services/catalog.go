package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

const (
	// fullRefreshAge forces a full metadata refresh even when TMDB reports no change.
	fullRefreshAge = 30 * 24 * time.Hour
	// changesWindow is the longest span TMDB's /changes accepts.
	changesWindow = 14 * 24 * time.Hour
	// imageMaxAgeMonths keeps cached images inside TMDB's 6-month cache limit.
	imageMaxAgeMonths = 5

	discoverPosterSize = "w342"
)

// imageKinds is the order images are cached in.
var imageKinds = []string{domain.ImageKindPoster, domain.ImageKindBackdrop, domain.ImageKindLogo}

type CatalogService struct {
	*Base
	tmdb clients.TMDB
}

func NewCatalogService(base *Base, tmdb clients.TMDB) *CatalogService {
	return &CatalogService{Base: base, tmdb: tmdb}
}

// TitleView is a Title as the HTTP layer shows it.
type TitleView struct {
	domain.Title
	Overview string
	AddedAt  time.Time
	// Images lists the cached image kinds.
	Images  []string
	Seasons []SeasonView
	// LanguagesOverride is nil when the Title uses the global wanted languages.
	LanguagesOverride []domain.WantedLanguage
	// Series is nil for movies.
	Series *repositories.SeriesSummary
}

type SeasonView struct {
	Number    int
	Monitored bool
	Episodes  []domain.Episode
}

// TitleUpdate fields that are nil stay as they are.
type TitleUpdate struct {
	Profile              *domain.ProfileID
	Monitored            *bool
	MonitorFutureSeasons *bool
	AllowUpgrades        *bool
}

// DiscoverItem is one TMDB result, marked with its Title when it's already in the library.
type DiscoverItem struct {
	Item clients.TmdbSearchItem
	// Title is set when the item is already in the library.
	Title     *domain.TitleID
	PosterURL string
}

func (s *CatalogService) Title(ctx context.Context, id domain.TitleID) (TitleView, error) {
	return s.view(ctx, id)
}

func (s *CatalogService) Titles(ctx context.Context, q repositories.TitleQuery) ([]TitleView, error) {
	rows, err := s.catalog.TitleRows(ctx, q)
	if err != nil {
		return nil, err
	}
	views := make([]TitleView, 0, len(rows))
	for _, row := range rows {
		view, err := s.summary(ctx, row)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	if err := s.summariseSeries(ctx, views); err != nil {
		return nil, err
	}
	return views, nil
}

// summariseSeries fills in each series' seasons, wanted episodes and next airing.
func (s *CatalogService) summariseSeries(ctx context.Context, views []TitleView) error {
	var series []domain.TitleID
	for _, v := range views {
		if v.Kind == domain.MediaKindSeries {
			series = append(series, v.ID)
		}
	}
	summaries, err := s.catalog.SeriesSummaries(ctx, series)
	if err != nil {
		return err
	}
	for i := range views {
		if views[i].Kind != domain.MediaKindSeries {
			continue
		}
		summary := summaries[views[i].ID]
		if !views[i].Monitored {
			summary.WantedEpisodes = 0
		}
		views[i].Series = &summary
	}
	return nil
}

func (s *CatalogService) summary(ctx context.Context, row models.TitleRow) (TitleView, error) {
	title, err := row.ToAPI()
	if err != nil {
		return TitleView{}, err
	}
	images, err := s.catalog.ImageRows(ctx, title.ID)
	if err != nil {
		return TitleView{}, err
	}
	override, err := row.OverrideLanguages()
	if err != nil {
		return TitleView{}, err
	}
	view := TitleView{Title: title, Overview: row.Overview, AddedAt: row.AddedAt.UTC(), Images: []string{}, Seasons: []SeasonView{}, LanguagesOverride: override}
	for _, img := range images {
		view.Images = append(view.Images, img.Kind)
	}
	return view, nil
}

func (s *CatalogService) view(ctx context.Context, id domain.TitleID) (TitleView, error) {
	row, err := s.catalog.TitleRow(ctx, id)
	if err != nil {
		return TitleView{}, err
	}
	view, err := s.summary(ctx, row)
	if err != nil {
		return TitleView{}, err
	}
	seasons, err := s.catalog.SeasonRows(ctx, id)
	if err != nil {
		return TitleView{}, err
	}
	episodes, err := s.catalog.TitleEpisodes(ctx, id)
	if err != nil {
		return TitleView{}, err
	}
	for _, season := range seasons {
		sv := SeasonView{Number: season.Number, Monitored: season.Monitored, Episodes: []domain.Episode{}}
		for _, e := range episodes {
			if e.SeasonNumber == season.Number {
				sv.Episodes = append(sv.Episodes, e.ToAPI())
			}
		}
		view.Seasons = append(view.Seasons, sv)
	}
	views := []TitleView{view}
	if err := s.summariseSeries(ctx, views); err != nil {
		return TitleView{}, err
	}
	return views[0], nil
}

// MonitorTracked handles a RequestApproved for a Title Catalog already tracks: it monitors it and reports
// handled. When the Title isn't tracked, handled is false and the caller fetches it from TMDB.
func (s *CatalogService) MonitorTracked(ctx context.Context, req events.RequestApproved) (handled bool, err error) {
	row, err := s.catalog.TitleByTmdbRow(ctx, req.Kind, req.Tmdb)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.monitorForRequest(ctx, row, req)
}

// monitorForRequest is a no-op for the request that created the Title, so a job that runs again adds nothing.
func (s *CatalogService) monitorForRequest(ctx context.Context, row models.TitleRow, req events.RequestApproved) error {
	if row.RequestID != nil && *row.RequestID == string(req.Request) {
		return nil
	}
	if domain.MediaKind(row.Kind) == domain.MediaKindSeries {
		return s.monitorSeriesForRequest(ctx, row, req)
	}
	row.Monitored = true
	if err := s.catalog.SaveTitle(ctx, row); err != nil {
		return err
	}
	return s.publish(ctx, events.MonitoringChanged{
		Title:     domain.TitleID(row.ID),
		Added:     []domain.EpisodeID{},
		Removed:   []domain.EpisodeID{},
		Movie:     Ptr(true),
		RequestID: Ptr(req.Request),
	})
}

// AddRequestedTitle fetches a requested Title from TMDB, stores it with the request's profile and monitoring,
// and publishes TitleAdded. Images are cached after the commit; a failed download is retried by the refresh job.
func (s *CatalogService) AddRequestedTitle(ctx context.Context, req events.RequestApproved) error {
	if req.Kind == domain.MediaKindSeries {
		return s.addRequestedSeries(ctx, req)
	}
	return s.addRequestedMovie(ctx, req)
}

func (s *CatalogService) addRequestedMovie(ctx context.Context, req events.RequestApproved) error {
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	movie, err := s.tmdb.Movie(ctx, req.Tmdb, meta.Language)
	if err != nil {
		return err
	}

	var added *domain.TitleID
	err = s.db.Write(ctx, func(ctx context.Context) error {
		existing, err := s.catalog.TitleByTmdbRow(ctx, domain.MediaKindMovie, req.Tmdb)
		if err == nil {
			return s.monitorForRequest(ctx, existing, req)
		}
		if !errors.Is(err, apperr.ErrNotFound) {
			return err
		}

		row, err := s.movieRow(movie, meta.ReleaseRegion)
		if err != nil {
			return err
		}
		row.ProfileID = string(req.Profile)
		row.Monitored = true
		row.Origin = string(domain.OriginRequest)
		row.RequestedBy = Ptr(string(req.User))
		row.RequestID = Ptr(string(req.Request))
		if err := s.catalog.CreateTitle(ctx, row); err != nil {
			return err
		}
		added = Ptr(domain.TitleID(row.ID))
		return s.publish(ctx, events.TitleAdded{
			Title:       domain.TitleID(row.ID),
			Kind:        domain.MediaKindMovie,
			External:    domain.ExternalIDs{Tmdb: req.Tmdb, Tvdb: row.TvdbID, Imdb: row.ImdbID},
			Profile:     req.Profile,
			Monitored:   []domain.EpisodeID{},
			Released:    row.Released,
			RequestedBy: Ptr(req.User),
			RequestID:   Ptr(req.Request),
			Origin:      domain.OriginRequest,
		})
	})
	if err != nil || added == nil {
		return err
	}
	if err := s.cacheImages(ctx, *added, movie.Images); err != nil {
		slog.WarnContext(ctx, "caching title images failed; the refresh job retries", "title", *added, "error", err)
	}
	return nil
}

// FailRequestedTitle tells Requests the Title could not be added.
func (s *CatalogService) FailRequestedTitle(ctx context.Context, req events.RequestApproved, cause error) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		return s.publish(ctx, events.TitleAddFailed{
			Tmdb:      req.Tmdb,
			Kind:      req.Kind,
			RequestID: Ptr(req.Request),
			Reason:    failureReason(cause),
		})
	})
}

func failureReason(err error) string {
	switch {
	case errors.Is(err, clients.ErrTmdbNotFound):
		return events.TitleAddFailedTmdbNotFound
	case errors.Is(err, clients.ErrTmdbUnauthorized):
		return events.TitleAddFailedTmdbUnauthorized
	default:
		return events.TitleAddFailedTmdbUnavailable
	}
}

func isTmdbError(err error) bool {
	return errors.Is(err, clients.ErrTmdbNotFound) || errors.Is(err, clients.ErrTmdbUnauthorized) || errors.Is(err, clients.ErrTmdbUnavailable)
}

func (s *CatalogService) movieRow(movie clients.TmdbMovie, region string) (models.TitleRow, error) {
	now := s.clock.Now().UTC()
	aliases, err := repositories.EncodeAliases(movie.AlternativeTitles)
	if err != nil {
		return models.TitleRow{}, err
	}
	row := models.TitleRow{
		ID:               string(domain.NewID[domain.TitleID]()),
		Kind:             string(domain.MediaKindMovie),
		TmdbID:           int64(movie.ID),
		ExternalIDSource: repositories.ExternalIDSourceTMDB,
		Aliases:          aliases,
		AddedAt:          now,
	}
	applyMovie(&row, movie, region, now)
	if releasedBy(row.ReleaseDates(), now) {
		row.Released, row.ReleasedAt = true, &now
	}
	return row, nil
}

// applyMovie copies TMDB metadata onto a row. A released movie stays released when dates move.
func applyMovie(row *models.TitleRow, movie clients.TmdbMovie, region string, now time.Time) {
	row.Name = movie.Title
	row.OriginalName = movie.OriginalTitle
	row.Overview = movie.Overview
	row.OriginalLanguage = string(movie.OriginalLanguage)
	row.RuntimeMinutes = movie.RuntimeMinutes
	if movie.ReleaseDate != nil {
		row.Year = movie.ReleaseDate.Year()
	}
	if movie.External.Imdb != nil || movie.External.Tvdb != nil {
		row.ImdbID, row.TvdbID, row.ExternalIDSource = movie.External.Imdb, movie.External.Tvdb, repositories.ExternalIDSourceTMDB
	}
	dates := resolveReleaseDates(movie.ReleaseDates, region)
	row.ReleaseTheatricalAt, row.ReleaseDigitalAt, row.ReleasePhysicalAt = dates.Theatrical, dates.Digital, dates.Physical
	row.MetadataRefreshedAt = now
}

// RunReleaseClock marks movies and episodes whose release point has passed as released and publishes one
// WantedReleased per monitored Title. Unmonitored ones are marked without an event.
func (s *CatalogService) RunReleaseClock(ctx context.Context) error {
	local := s.clock.Now()
	now := local.UTC()
	movie, unreleased := domain.MediaKindMovie, false
	return s.db.Write(ctx, func(ctx context.Context) error {
		released, err := s.releaseEpisodes(ctx, local)
		if err != nil {
			return err
		}
		rows, err := s.catalog.TitleRows(ctx, repositories.TitleQuery{Filter: domain.TitleFilter{Kind: &movie, Released: &unreleased}})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if !releasedBy(row.ReleaseDates(), now) {
				continue
			}
			row.Released, row.ReleasedAt = true, &now
			if err := s.catalog.SaveTitle(ctx, row); err != nil {
				return err
			}
			if row.Monitored {
				released = append(released, events.WantedReleased{Title: domain.TitleID(row.ID), Episodes: []domain.EpisodeID{}})
			}
		}
		for _, event := range released {
			if err := s.publish(ctx, event); err != nil {
				return err
			}
		}
		return nil
	})
}

// RefreshMovies refreshes movies on the movie schedule. See refreshTitles.
func (s *CatalogService) RefreshMovies(ctx context.Context) error {
	return s.refreshTitles(ctx, repositories.TitleQuery{Filter: domain.TitleFilter{Kind: Ptr(domain.MediaKindMovie)}}, movieRefreshInterval)
}

// RefreshContinuingSeries refreshes the series that can get new episodes. See refreshTitles.
func (s *CatalogService) RefreshContinuingSeries(ctx context.Context) error {
	return s.refreshSeriesWith(ctx, domain.SeriesStatusContinuing, continuingSeriesRefreshInterval)
}

// RefreshEndedSeries refreshes the ended series, which change less often. See refreshTitles.
func (s *CatalogService) RefreshEndedSeries(ctx context.Context) error {
	return s.refreshSeriesWith(ctx, domain.SeriesStatusEnded, endedSeriesRefreshInterval)
}

func (s *CatalogService) refreshSeriesWith(ctx context.Context, status string, interval settings.Key[settings.Duration]) error {
	return s.refreshTitles(ctx, repositories.TitleQuery{Filter: domain.TitleFilter{Kind: Ptr(domain.MediaKindSeries)}, SeriesStatus: status}, interval)
}

// refreshTitles refreshes the Titles TMDB reports as changed within the run's interval and any not fully
// refreshed for 30 days, and re-fetches stale images for the rest. An invalid key pauses refreshing until
// TMDB is healthy again.
func (s *CatalogService) refreshTitles(ctx context.Context, query repositories.TitleQuery, intervalKey settings.Key[settings.Duration]) error {
	if paused, err := RefreshPaused.Get(ctx, s.settings); err != nil || paused {
		return err
	}
	interval, err := intervalKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	changedIDs, err := s.tmdb.Changes(ctx, *query.Filter.Kind, now.Add(-min(interval.Std(), changesWindow)))
	if err != nil {
		return s.pauseOnUnauthorized(ctx, err)
	}
	changed := map[domain.TmdbID]bool{}
	for _, id := range changedIDs {
		changed[id] = true
	}

	rows, err := s.catalog.TitleRows(ctx, query)
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		id := domain.TitleID(row.ID)
		if changed[domain.TmdbID(row.TmdbID)] || row.MetadataRefreshedAt.Before(now.Add(-fullRefreshAge)) {
			err = s.RefreshTitle(ctx, id)
		} else {
			err = s.refreshStaleImages(ctx, id)
		}
		if errors.Is(err, clients.ErrTmdbUnauthorized) {
			return s.pauseOnUnauthorized(ctx, err)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("title %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func (s *CatalogService) pauseOnUnauthorized(ctx context.Context, err error) error {
	if !errors.Is(err, clients.ErrTmdbUnauthorized) {
		return err
	}
	slog.WarnContext(ctx, "TMDB rejected the key; metadata refresh paused until the connection is healthy", "error", err)
	return RefreshPaused.Set(ctx, s.settings, true)
}

// ResumeRefresh clears the pause set by an invalid TMDB key.
func (s *CatalogService) ResumeRefresh(ctx context.Context) error {
	return RefreshPaused.Set(ctx, s.settings, false)
}

// QueueRefresh refreshes a Title in the background.
func (s *CatalogService) QueueRefresh(ctx context.Context, id domain.TitleID) error {
	if _, err := s.catalog.TitleRow(ctx, id); err != nil {
		return err
	}
	return s.jobs.Enqueue(ctx, RefreshTitle{Title: id})
}

// RefreshTitle re-reads a Title's metadata and images from TMDB.
func (s *CatalogService) RefreshTitle(ctx context.Context, id domain.TitleID) error {
	row, err := s.catalog.TitleRow(ctx, id)
	if err != nil {
		return err
	}
	if domain.MediaKind(row.Kind) == domain.MediaKindSeries {
		return s.refreshSeries(ctx, row)
	}
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	movie, err := s.tmdb.Movie(ctx, domain.TmdbID(row.TmdbID), meta.Language)
	if err != nil {
		return err
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.catalog.TitleRow(ctx, id)
		if err != nil {
			return err
		}
		aliases, err := repositories.EncodeAliases(movie.AlternativeTitles)
		if err != nil {
			return err
		}
		current.Aliases = aliases
		applyMovie(&current, movie, meta.ReleaseRegion, s.clock.Now().UTC())
		return s.catalog.SaveTitle(ctx, current)
	})
	if err != nil {
		return err
	}
	return s.cacheImages(ctx, id, movie.Images)
}

// refreshStaleImages re-downloads cached images older than five months from their stored TMDB paths.
func (s *CatalogService) refreshStaleImages(ctx context.Context, id domain.TitleID) error {
	rows, err := s.catalog.ImageRows(ctx, id)
	if err != nil {
		return err
	}
	stored := clients.TmdbImages{}
	for _, row := range rows {
		setImagePath(&stored, row.Kind, row.TmdbPath)
	}
	return s.cacheImages(ctx, id, stored)
}

// cacheImages downloads images that are new, changed or stale, and drops ones TMDB no longer has.
func (s *CatalogService) cacheImages(ctx context.Context, id domain.TitleID, wanted clients.TmdbImages) error {
	rows, err := s.catalog.ImageRows(ctx, id)
	if err != nil {
		return err
	}
	cached := map[string]models.ImageRow{}
	for _, row := range rows {
		cached[row.Kind] = row
	}
	staleBefore := s.clock.Now().UTC().AddDate(0, -imageMaxAgeMonths, 0)

	var errs []error
	for _, kind := range imageKinds {
		path := imagePath(wanted, kind)
		row, isCached := cached[kind]
		switch {
		case path == "" && isCached:
			errs = append(errs, s.dropImage(ctx, id, kind))
		case path == "":
		case isCached && row.TmdbPath == path && !row.FetchedAt.Before(staleBefore):
		default:
			errs = append(errs, s.downloadImage(ctx, id, kind, path))
		}
	}
	return errors.Join(errs...)
}

func (s *CatalogService) downloadImage(ctx context.Context, id domain.TitleID, kind, path string) error {
	local, err := s.images.Download(ctx, string(id), kind, path)
	if err != nil {
		return fmt.Errorf("%s image: %w", kind, err)
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		if _, err := s.catalog.TitleRow(ctx, id); err != nil {
			return err
		}
		return s.catalog.SaveImage(ctx, models.ImageRow{TitleID: string(id), Kind: kind, TmdbPath: path, LocalPath: local, FetchedAt: s.clock.Now().UTC()})
	})
}

func (s *CatalogService) dropImage(ctx context.Context, id domain.TitleID, kind string) error {
	err := s.db.Write(ctx, func(ctx context.Context) error { return s.catalog.DeleteImage(ctx, id, kind) })
	return errors.Join(err, s.images.RemoveKind(string(id), kind))
}

func imagePath(images clients.TmdbImages, kind string) string {
	switch kind {
	case domain.ImageKindPoster:
		return images.Poster
	case domain.ImageKindBackdrop:
		return images.Backdrop
	default:
		return images.Logo
	}
}

func setImagePath(images *clients.TmdbImages, kind, path string) {
	switch kind {
	case domain.ImageKindPoster:
		images.Poster = path
	case domain.ImageKindBackdrop:
		images.Backdrop = path
	default:
		images.Logo = path
	}
}

// UpdateTitle applies an admin's change and publishes ProfileChanged and MonitoringChanged. Turning a series
// on or off adds or removes all its monitored episodes.
func (s *CatalogService) UpdateTitle(ctx context.Context, id domain.TitleID, update TitleUpdate) (TitleView, error) {
	var view TitleView
	err := s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.updateTitle(ctx, id, update); err != nil {
			return err
		}
		var err error
		view, err = s.view(ctx, id)
		return err
	})
	return view, err
}

func (s *CatalogService) updateTitle(ctx context.Context, id domain.TitleID, update TitleUpdate) error {
	row, err := s.catalog.TitleRow(ctx, id)
	if err != nil {
		return err
	}
	var messages []domain.Message
	if update.Profile != nil && string(*update.Profile) != row.ProfileID {
		messages = append(messages, events.ProfileChanged{Title: id, From: domain.ProfileID(row.ProfileID), To: *update.Profile})
		row.ProfileID = string(*update.Profile)
	}
	if update.Monitored != nil && *update.Monitored != row.Monitored {
		row.Monitored = *update.Monitored
		event := events.MonitoringChanged{Title: id, Added: []domain.EpisodeID{}, Removed: []domain.EpisodeID{}, Movie: Ptr(row.Monitored)}
		if domain.MediaKind(row.Kind) == domain.MediaKindSeries {
			if event, err = s.seriesMonitoringChanged(ctx, row); err != nil {
				return err
			}
		}
		messages = append(messages, event)
	}
	if update.MonitorFutureSeasons != nil {
		row.MonitorFutureSeasons = *update.MonitorFutureSeasons
	}
	if update.AllowUpgrades != nil {
		row.AllowUpgrades = *update.AllowUpgrades
	}
	if err := s.catalog.SaveTitle(ctx, row); err != nil {
		return err
	}
	for _, ev := range messages {
		if err := s.publish(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceProfile moves every title on a deleted profile to its replacement, publishing ProfileChanged for each.
func (s *CatalogService) ReplaceProfile(ctx context.Context, deleted events.ProfileDeleted) error {
	ids, err := s.catalog.TitlesOnProfile(ctx, deleted.Profile)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.updateTitle(ctx, id, TitleUpdate{Profile: &deleted.ReplacedBy}); err != nil {
			return err
		}
	}
	return nil
}

// RemoveTitle deletes the Title's rows and cached images and publishes TitleRemoved. Other contexts
// clean up their own data, and Library deletes the files: Magpie knows every file in the library.
func (s *CatalogService) RemoveTitle(ctx context.Context, id domain.TitleID) error {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		if _, err := s.catalog.TitleRow(ctx, id); err != nil {
			return err
		}
		if err := s.catalog.DeleteTitle(ctx, id); err != nil {
			return err
		}
		if err := s.catalog.ForgetScanMatches(ctx, id); err != nil {
			return err
		}
		return s.publish(ctx, events.TitleRemoved{Title: id, DeleteFiles: true})
	})
	if err != nil {
		return err
	}
	return s.images.Remove(string(id))
}

// Discover searches TMDB, or lists this week's trending titles for an empty query.
func (s *CatalogService) Discover(ctx context.Context, query string) ([]DiscoverItem, error) {
	var items []clients.TmdbSearchItem
	if query = strings.TrimSpace(query); query == "" {
		trending, err := s.tmdb.Trending(ctx, clients.TmdbTrendingWeek)
		if err != nil {
			return nil, err
		}
		items = trending
	} else {
		page, err := s.tmdb.Search(ctx, query, 1)
		if err != nil {
			return nil, err
		}
		items = page.Items
	}

	idsByKind := map[domain.MediaKind][]domain.TmdbID{}
	for _, item := range items {
		idsByKind[item.Kind] = append(idsByKind[item.Kind], item.ID)
	}
	trackedByKind := map[domain.MediaKind]map[domain.TmdbID]domain.TitleID{}
	for kind, ids := range idsByKind {
		tracked, err := s.catalog.Tracked(ctx, kind, ids)
		if err != nil {
			return nil, err
		}
		trackedByKind[kind] = tracked
	}

	results := make([]DiscoverItem, 0, len(items))
	for _, item := range items {
		result := DiscoverItem{Item: item}
		if item.PosterPath != "" {
			result.PosterURL = s.tmdb.ImageURL(item.PosterPath, discoverPosterSize)
		}
		if id, ok := trackedByKind[item.Kind][item.ID]; ok {
			result.Title = &id
		}
		results = append(results, result)
	}
	return results, nil
}

// DiscoverSeason is one season a request's scope picker offers.
type DiscoverSeason struct {
	Number    int
	Episodes  int
	Monitored bool
}

// DiscoverDetail is one movie or series as request rows and the request scope picker show it.
type DiscoverDetail struct {
	DiscoverItem
	// View is set when the Title is tracked; its cached poster is used instead of TMDB's.
	View    *TitleView
	Seasons []DiscoverSeason
}

// DiscoverDetail reads a tracked Title from the library, and anything else from TMDB.
func (s *CatalogService) DiscoverDetail(ctx context.Context, kind domain.MediaKind, id domain.TmdbID) (DiscoverDetail, error) {
	row, err := s.catalog.TitleByTmdbRow(ctx, kind, id)
	if err == nil {
		return s.trackedDetail(ctx, row)
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return DiscoverDetail{}, err
	}
	meta, err := metadataSetting.Get(ctx, s.settings)
	if err != nil {
		return DiscoverDetail{}, err
	}
	detail := DiscoverDetail{Seasons: []DiscoverSeason{}}
	var poster string
	if kind == domain.MediaKindMovie {
		movie, err := s.tmdb.Movie(ctx, id, meta.Language)
		if err != nil {
			return DiscoverDetail{}, err
		}
		detail.Item = clients.TmdbSearchItem{ID: id, Kind: kind, Name: movie.Title, OriginalName: movie.OriginalTitle, Year: yearOf(movie.ReleaseDate), Overview: movie.Overview}
		poster = movie.Images.Poster
	} else {
		series, err := s.tmdb.Series(ctx, id, meta.Language)
		if err != nil {
			return DiscoverDetail{}, err
		}
		detail.Item = clients.TmdbSearchItem{ID: id, Kind: kind, Name: series.Name, OriginalName: series.OriginalName, Year: yearOf(series.FirstAirDate), Overview: series.Overview}
		poster = series.Images.Poster
		for _, season := range series.Seasons {
			detail.Seasons = append(detail.Seasons, DiscoverSeason{Number: season.Number, Episodes: season.EpisodeCount})
		}
	}
	if poster != "" {
		detail.PosterURL = s.tmdb.ImageURL(poster, discoverPosterSize)
	}
	return detail, nil
}

func (s *CatalogService) trackedDetail(ctx context.Context, row models.TitleRow) (DiscoverDetail, error) {
	view, err := s.view(ctx, domain.TitleID(row.ID))
	if err != nil {
		return DiscoverDetail{}, err
	}
	detail := DiscoverDetail{
		DiscoverItem: DiscoverItem{
			Item:  clients.TmdbSearchItem{ID: view.External.Tmdb, Kind: view.Kind, Name: view.Name, OriginalName: view.OriginalName, Year: view.Year, Overview: view.Overview},
			Title: &view.ID,
		},
		View:    &view,
		Seasons: make([]DiscoverSeason, 0, len(view.Seasons)),
	}
	for _, season := range view.Seasons {
		detail.Seasons = append(detail.Seasons, DiscoverSeason{Number: season.Number, Episodes: len(season.Episodes), Monitored: season.Monitored})
	}
	return detail, nil
}

func yearOf(date *time.Time) int {
	if date == nil {
		return 0
	}
	return date.Year()
}

func (s *CatalogService) Settings(ctx context.Context) (MetadataSettings, error) {
	return metadataSetting.Get(ctx, s.settings)
}

func (s *CatalogService) UpdateSettings(ctx context.Context, m MetadataSettings) (MetadataSettings, error) {
	if err := m.Validate(); err != nil {
		return MetadataSettings{}, err
	}
	return m, metadataSetting.Set(ctx, s.settings, m)
}

func (s *CatalogService) publish(ctx context.Context, m domain.Message) error {
	return s.events.Publish(ctx, m)
}
