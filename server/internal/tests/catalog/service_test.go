package catalog_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/services"
)

const (
	conclaveTmdb domain.TmdbID    = 974576
	day                           = 24 * time.Hour
	profileP     domain.ProfileID = "P"
	profileQ     domain.ProfileID = "Q"
)

func conclave(dates ...clients.TmdbReleaseDate) clients.TmdbMovie {
	return clients.TmdbMovie{
		ID:               conclaveTmdb,
		Title:            "Conclave",
		OriginalTitle:    "Conclave",
		OriginalLanguage: "en",
		Overview:         "Cardinals elect a pope.",
		ReleaseDate:      ptr(startOfTest.AddDate(-1, 0, 0)),
		RuntimeMinutes:   120,
		ReleaseDates:     dates,
		Images:           clients.TmdbImages{Poster: posterPath, Backdrop: backdropPath},
	}
}

func releaseOn(region string, kind clients.TmdbReleaseType, date time.Time) clients.TmdbReleaseDate {
	return clients.TmdbReleaseDate{Region: region, Type: kind, Date: date}
}

func approved(profile domain.ProfileID) events.RequestApproved {
	return events.RequestApproved{
		Request: domain.NewID[domain.RequestID](),
		User:    domain.NewID[domain.UserID](),
		Kind:    domain.MediaKindMovie,
		Tmdb:    conclaveTmdb,
		Scope:   domain.ScopeMovie,
		Profile: profile,
	}
}

func addMovie(t *testing.T, h *harness, movie clients.TmdbMovie) domain.Title {
	t.Helper()
	h.tmdb.PutMovie(movie)
	h.deliver(approved(profileP))
	title, err := h.repo.TitleByTmdb(context.Background(), domain.MediaKindMovie, movie.ID)
	if err != nil {
		t.Fatal(err)
	}
	return title
}

// Seed catalog #1.
func TestRequestApprovedAddsAMonitoredMovie(t *testing.T) {
	h := newHarness(t)
	h.tmdb.PutMovie(conclave(releaseOn(services.DefaultReleaseRegion, clients.TmdbReleaseDigital, startOfTest.Add(-day))))
	req := approved(profileP)

	h.deliver(req)

	title, err := h.repo.TitleByTmdb(context.Background(), domain.MediaKindMovie, conclaveTmdb)
	if err != nil {
		t.Fatal(err)
	}
	if title.Profile != profileP || !title.Monitored || title.Origin != domain.OriginRequest || !title.Released {
		t.Errorf("title = %+v", title)
	}
	if title.RequestedBy == nil || *title.RequestedBy != req.User {
		t.Errorf("requestedBy = %v", title.RequestedBy)
	}
	added := h.app.Events[events.TitleAdded]()
	if len(added) != 1 {
		t.Fatalf("TitleAdded published %d times", len(added))
	}
	got := added[0]
	if got.Title != title.ID || got.RequestID == nil || *got.RequestID != req.Request || got.Origin != domain.OriginRequest || !got.Released || got.Profile != profileP {
		t.Errorf("TitleAdded = %+v", got)
	}
	for _, kind := range []string{domain.ImageKindPoster, domain.ImageKindBackdrop} {
		if _, err := h.repo.ImagePath(context.Background(), title.ID, kind); err != nil {
			t.Errorf("%s not cached: %v", kind, err)
		}
	}
}

// Seed catalog #2.
func TestRequestApprovedHandledTwiceAddsOneTitle(t *testing.T) {
	h := newHarness(t)
	h.tmdb.PutMovie(conclave())
	req := approved(profileP)

	h.deliver(req)
	h.app.Enqueue(services.AddTitle{Request: req})
	h.deliver(req)

	titles, err := h.repo.Titles(context.Background(), domain.TitleFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(titles) != 1 {
		t.Errorf("titles = %d, want 1", len(titles))
	}
	if added := h.app.Events[events.TitleAdded](); len(added) != 1 {
		t.Errorf("TitleAdded published %d times", len(added))
	}
	if changed := h.app.Events[events.MonitoringChanged](); len(changed) != 0 {
		t.Errorf("MonitoringChanged = %+v for a repeated request", changed)
	}
}

func TestRequestApprovedForATrackedMovieMonitorsItAndKeepsItsProfile(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	if _, err := h.service.UpdateTitle(context.Background(), title.ID, services.TitleUpdate{Monitored: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	second := approved(profileQ)
	h.deliver(second)

	got, _ := h.repo.Title(context.Background(), title.ID)
	if !got.Monitored || got.Profile != profileP {
		t.Errorf("title = %+v, want monitored with profile P", got)
	}
	changed := h.app.Events[events.MonitoringChanged]()
	last := changed[len(changed)-1]
	if last.RequestID == nil || *last.RequestID != second.Request || last.Movie == nil || !*last.Movie {
		t.Errorf("MonitoringChanged = %+v", last)
	}
	if added := h.app.Events[events.TitleAdded](); len(added) != 1 {
		t.Errorf("TitleAdded published %d times", len(added))
	}
}

// Seed catalog #4.
func TestRequestApprovedForAMovieTmdbDoesNotKnowPublishesTitleAddFailed(t *testing.T) {
	h := newHarness(t)
	req := approved(profileP)

	h.deliver(req)

	if titles, _ := h.repo.Titles(context.Background(), domain.TitleFilter{}); len(titles) != 0 {
		t.Errorf("titles = %+v", titles)
	}
	failed := h.app.Events[events.TitleAddFailed]()
	if len(failed) != 1 || failed[0].Reason != events.TitleAddFailedTmdbNotFound || failed[0].RequestID == nil || *failed[0].RequestID != req.Request {
		t.Errorf("TitleAddFailed = %+v", failed)
	}
	if calls := h.tmdb.Called(fakes.TMDBMovie); calls != 1 {
		t.Errorf("a 404 was retried: %d calls", calls)
	}
}

func TestTmdbOutageRetriesThreeTimesThenPublishesTitleAddFailed(t *testing.T) {
	h := newHarness(t)
	h.tmdb.FailAlways(fakes.TMDBMovie, clients.ErrTmdbUnavailable)

	h.deliver(approved(profileP))
	for retry, wait := range services.AddTitleRetries {
		if failed := h.app.Events[events.TitleAddFailed](); len(failed) != 0 {
			t.Fatalf("TitleAddFailed = %+v before retry %d", failed, retry+1)
		}
		h.app.Advance(wait - time.Second)
		if calls := h.tmdb.Called(fakes.TMDBMovie); calls != 1+retry {
			t.Errorf("TMDB calls = %d before the wait of %v ends, want %d", calls, wait, 1+retry)
		}
		h.app.Advance(time.Second)
	}

	if calls := h.tmdb.Called(fakes.TMDBMovie); calls != 4 {
		t.Errorf("TMDB calls = %d, want 1 + 3 retries", calls)
	}
	failed := h.app.Events[events.TitleAddFailed]()
	if len(failed) != 1 || failed[0].Reason != events.TitleAddFailedTmdbUnavailable {
		t.Errorf("TitleAddFailed = %+v", failed)
	}
}

func TestTmdbOutageThatRecoversAddsTheTitle(t *testing.T) {
	h := newHarness(t)
	h.tmdb.PutMovie(conclave())
	h.tmdb.FailNext(fakes.TMDBMovie, clients.ErrTmdbUnavailable, clients.ErrTmdbUnavailable)

	h.deliver(approved(profileP))
	h.app.Advance(services.AddTitleRetries[0])
	h.app.Advance(services.AddTitleRetries[1])

	if added := h.app.Events[events.TitleAdded](); len(added) != 1 {
		t.Errorf("TitleAdded published %d times", len(added))
	}
	if failed := h.app.Events[events.TitleAddFailed](); len(failed) != 0 {
		t.Errorf("TitleAddFailed = %+v", failed)
	}
}

// Seed catalog #7.
func TestReleaseClockReleasesAMovieWhoseOnlyDigitalDateIsInAnotherRegion(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave(releaseOn("GB", clients.TmdbReleaseDigital, startOfTest.Add(5*day))))
	if title.Released {
		t.Fatal("released before its digital date")
	}

	h.app.Advance(6 * day)
	h.run(releaseClock)
	h.run(releaseClock)

	got, _ := h.repo.Title(context.Background(), title.ID)
	if !got.Released || got.ReleasedAt == nil || !got.ReleasedAt.Equal(h.app.Now()) {
		t.Errorf("title = %+v", got)
	}
	released := h.app.Events[events.WantedReleased]()
	if len(released) != 1 || released[0].Title != title.ID {
		t.Errorf("WantedReleased = %+v, want one for the title", released)
	}
}

// Seed catalog #8.
func TestReleaseClockUsesTheatricalPlusNinetyDays(t *testing.T) {
	h := newHarness(t)
	theatrical := startOfTest.Add(-day)
	title := addMovie(t, h, conclave(releaseOn(services.DefaultReleaseRegion, clients.TmdbReleaseTheatrical, theatrical)))

	h.app.Advance(88 * day)
	h.run(releaseClock)
	if got, _ := h.repo.Title(context.Background(), title.ID); got.Released {
		t.Fatal("released 89 days after the theatrical date")
	}

	h.app.Advance(day)
	h.run(releaseClock)
	h.run(releaseClock)
	if got, _ := h.repo.Title(context.Background(), title.ID); !got.Released {
		t.Error("not released 90 days after the theatrical date")
	}
	if released := h.app.Events[events.WantedReleased](); len(released) != 1 {
		t.Errorf("WantedReleased published %d times", len(released))
	}
}

func TestReleaseClockNeverReleasesAMovieWithoutDates(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())

	h.app.Advance(10 * 365 * day)
	h.run(releaseClock)

	if got, _ := h.repo.Title(context.Background(), title.ID); got.Released {
		t.Error("a movie with no dates was released")
	}
	if released := h.app.Events[events.WantedReleased](); len(released) != 0 {
		t.Errorf("WantedReleased = %+v", released)
	}
}

func TestReleaseClockMarksUnmonitoredMoviesWithoutAnEvent(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave(releaseOn(services.DefaultReleaseRegion, clients.TmdbReleasePhysical, startOfTest.Add(day))))
	if _, err := h.service.UpdateTitle(context.Background(), title.ID, services.TitleUpdate{Monitored: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	h.app.Advance(2 * day)
	h.run(releaseClock)

	if got, _ := h.repo.Title(context.Background(), title.ID); !got.Released {
		t.Error("not released")
	}
	if released := h.app.Events[events.WantedReleased](); len(released) != 0 {
		t.Errorf("WantedReleased = %+v for an unmonitored movie", released)
	}
}

// Seed catalog #14.
func TestRefreshRefetchesImagesOlderThanFiveMonths(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	h.ageImage(title.ID, domain.ImageKindPoster, h.app.Now().AddDate(0, -5, -1))
	h.ageImage(title.ID, domain.ImageKindBackdrop, h.app.Now().AddDate(0, -4, 0))
	downloads := h.tmdb.Called(fakes.TMDBImage)

	h.run(movieRefresh)

	if got := h.tmdb.Called(fakes.TMDBImage) - downloads; got != 1 {
		t.Errorf("image downloads = %d, want only the stale poster", got)
	}
	if img := h.image(title.ID, domain.ImageKindPoster); !img.FetchedAt.Equal(h.app.Now()) {
		t.Errorf("poster fetchedAt = %v, want %v", img.FetchedAt, h.app.Now())
	}
	if calls := h.tmdb.Called(fakes.TMDBMovie); calls != 1 {
		t.Errorf("an unchanged movie refreshed in full before 30 days: %d Movie calls", calls)
	}
}

func TestRefreshUpdatesMoviesTmdbChangedAndThoseNotRefreshedFor30Days(t *testing.T) {
	h := newHarness(t)
	movie := conclave()
	title := addMovie(t, h, movie)

	movie.Overview = "A new overview."
	h.tmdb.PutMovie(movie)
	h.app.Advance(31 * day)
	h.run(movieRefresh)
	if view, _ := h.service.Title(context.Background(), title.ID); view.Overview != movie.Overview {
		t.Errorf("overview = %q after a 30-day refresh", view.Overview)
	}

	movie.Overview = "Changed on TMDB."
	h.tmdb.PutMovie(movie)
	h.tmdb.MarkChanged(domain.MediaKindMovie, conclaveTmdb, h.app.Now())
	h.app.Advance(day)
	h.run(movieRefresh)
	if view, _ := h.service.Title(context.Background(), title.ID); view.Overview != movie.Overview {
		t.Errorf("overview = %q after a TMDB change", view.Overview)
	}
}

// Seed catalog #15. The connection status itself is the platform health probe's job.
func TestUnauthorizedTmdbPausesRefreshAndTitlesStayReadable(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	h.tmdb.FailAlways(fakes.TMDBChanges, clients.ErrTmdbUnauthorized)

	h.run(movieRefresh)
	h.run(movieRefresh)

	if calls := h.tmdb.Called(fakes.TMDBChanges); calls != 1 {
		t.Errorf("TMDB calls = %d, want only the refused one", calls)
	}
	if _, err := h.repo.Title(context.Background(), title.ID); err != nil {
		t.Errorf("Title while TMDB is unauthorized: %v", err)
	}

	h.deliver(events.ServiceHealthChanged{Service: domain.ServiceTMDB, Healthy: true})
	h.tmdb.FailAlways(fakes.TMDBChanges, nil)
	h.run(movieRefresh)
	if calls := h.tmdb.Called(fakes.TMDBChanges); calls != 2 {
		t.Errorf("TMDB calls = %d after TMDB is healthy again, want 2", calls)
	}
}

func TestOtherServicesBecomingHealthyLeaveRefreshPaused(t *testing.T) {
	h := newHarness(t)
	if err := services.RefreshPaused.Set(context.Background(), h.store, true); err != nil {
		t.Fatal(err)
	}
	h.deliver(events.ServiceHealthChanged{Service: domain.ServiceJellyfin, Healthy: true})
	if paused, _ := services.RefreshPaused.Get(context.Background(), h.store); !paused {
		t.Error("a Jellyfin health event resumed TMDB refresh")
	}
}

func TestRemovingATitleDeletesItsImageFiles(t *testing.T) {
	h := newHarness(t)
	title := addMovie(t, h, conclave())
	poster := h.image(title.ID, domain.ImageKindPoster).LocalPath

	if err := h.service.RemoveTitle(context.Background(), title.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(poster); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("poster file still there: %v", err)
	}
}
