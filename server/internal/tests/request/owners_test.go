package request_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/services"

	"github.com/bwees/gusset/apperr"
)

const libraryPath = requestsPath + "/library/"

// availableMovie is a tracked movie whose file is in the library, requested and owned by the requester.
func availableMovie(t *testing.T, h *harness) (domain.TitleID, dtos.RequestResponse) {
	t.Helper()
	first := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &first.ID, Origin: domain.OriginRequest})
	h.library.Put(domain.MediaFile{ID: domain.NewID[domain.MediaFileID](), Title: title, RootFolder: "/media/movies", Path: "/media/movies/Dune/Dune.mkv", Available: true}, "")
	h.deliver(events.ItemAvailable{Title: title})
	return title, first
}

func TestJoiningATitleInTheLibraryIsAvailableAtOnce(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)

	joined := h.create(h.requester, movie(duneTmdb))
	h.deliver(events.MonitoringChanged{Title: title, RequestID: &joined.ID})

	if got := h.request(joined.ID); got.Status != domain.StatusAvailable {
		t.Errorf("joined request = %+v, want AVAILABLE", got)
	}
	available := published[events.RequestAvailable](h)
	if !slices.Contains(available, events.RequestAvailable{Request: joined.ID, User: h.requester.User, Title: title}) {
		t.Errorf("RequestAvailable = %+v, want one for the joined request", available)
	}
	if got := h.owners(title); !slices.Equal(got, slices.Sorted(slices.Values([]domain.UserID{h.admin.User, h.requester.User}))) {
		t.Errorf("owners = %v, want the admin and the requester", got)
	}
}

func TestAJoinedSeriesCountsTheEpisodesAlreadyInTheLibrary(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series(severanceTmdb, [2]int{1, 1}, [2]int{1, 2})
	h.library.Put(domain.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: title, RootFolder: "/media/tv", Path: "/media/tv/Severance/S01E01.mkv", Available: true,
		Episodes: []domain.EpisodeRef{{Episode: episodes[0], Season: 1, Number: 1}},
	}, "")
	h.own(title, h.admin.User)

	joined := h.create(h.requester, seasons(severanceTmdb, 1))
	h.deliver(events.MonitoringChanged{Title: title, RequestID: &joined.ID})

	got := h.request(joined.ID)
	if got.Status != domain.StatusPartiallyAvailable || got.AvailableItems != 1 || got.TotalItems != 2 {
		t.Errorf("joined request = %+v, want 1 of 2 items available", got)
	}
}

func TestRemovingATitleKeepsItForTheOtherOwners(t *testing.T) {
	h := newHarness(t)
	title, first := availableMovie(t, h)
	joined := h.create(h.requester, movie(duneTmdb))
	h.deliver(events.MonitoringChanged{Title: title, RequestID: &joined.ID})

	if rec := h.do(http.MethodDelete, libraryPath+string(title), nil, h.requester); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d: %s", rec.Code, rec.Body)
	}

	if got := h.owners(title); !slices.Equal(got, []domain.UserID{h.admin.User}) {
		t.Errorf("owners = %v, want only the admin", got)
	}
	if _, err := h.repo.Request(context.Background(), joined.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("the requester's request is still there: %v", err)
	}
	if got := h.request(first.ID); got.Status != domain.StatusAvailable {
		t.Errorf("the admin's request = %+v, want it unchanged", got)
	}
	if removed := published[events.LastOwnerRemoved](h); len(removed) != 0 {
		t.Errorf("LastOwnerRemoved = %+v, want none while the admin keeps the title", removed)
	}
	if tagged := h.tagged(); tagged[len(tagged)-1] != title {
		t.Errorf("tag tasks = %v, want the title tagged again", tagged)
	}
}

func TestTheLastOwnerRemovingATitleRemovesItFromMagpie(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)

	if rec := h.do(http.MethodDelete, libraryPath+string(title), nil, h.admin); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d: %s", rec.Code, rec.Body)
	}

	removed := published[events.LastOwnerRemoved](h)
	if len(removed) != 1 || removed[0] != (events.LastOwnerRemoved{Title: title, User: h.admin.User}) {
		t.Errorf("LastOwnerRemoved = %+v", removed)
	}
}

func TestRemovingATitleThatIsNotInYourLibraryIsNotFound(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)

	rec := h.do(http.MethodDelete, libraryPath+string(title), nil, h.requester)

	if rec.Code != http.StatusNotFound || apptest.Problem(t, rec).Code != services.ErrNotOwner.Code {
		t.Errorf("remove = %d: %s", rec.Code, rec.Body)
	}
	if got := h.owners(title); !slices.Equal(got, []domain.UserID{h.admin.User}) {
		t.Errorf("owners = %v, want them unchanged", got)
	}
}

func TestATitleAddedWithoutARequestGoesToTheAdmins(t *testing.T) {
	h := newHarness(t)
	title := h.movieTitle(duneTmdb, true)

	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, Origin: domain.OriginLibraryScan})

	if got := h.owners(title); !slices.Equal(got, []domain.UserID{h.admin.User}) {
		t.Errorf("owners = %v, want the admin", got)
	}
	if got := h.tagged(); !slices.Equal(got, []domain.TitleID{title}) {
		t.Errorf("tag tasks = %v, want one for the title", got)
	}
}

func TestMyLibraryListsTheViewersTitles(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)

	if got := decode[dtos.MyLibraryResponse](t, h.do(http.MethodGet, requestsPath+"/library", nil, h.admin)); !slices.Equal(got.TitleIDs, []domain.TitleID{title}) {
		t.Errorf("admin library = %v", got.TitleIDs)
	}
	if got := decode[dtos.MyLibraryResponse](t, h.do(http.MethodGet, requestsPath+"/library", nil, h.requester)); len(got.TitleIDs) != 0 {
		t.Errorf("requester library = %v, want empty", got.TitleIDs)
	}
}

func TestTitleOwnersAreForAdmins(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)
	path := requestsPath + "/titles/" + string(title) + "/owners"

	got := decode[dtos.TitleOwnersResponse](t, h.do(http.MethodGet, path, nil, h.admin))
	if len(got.Owners) != 1 || got.Owners[0] != (dtos.RequesterResponse{ID: h.admin.User, DisplayName: adminName}) {
		t.Errorf("owners = %+v", got.Owners)
	}
	if rec := h.do(http.MethodGet, path, nil, h.requester); rec.Code != http.StatusForbidden {
		t.Errorf("requester = %d, want 403", rec.Code)
	}
}

func TestAChangedFileTagsItsTitleAgain(t *testing.T) {
	h := newHarness(t)
	title := h.movieTitle(duneTmdb, true)
	file := domain.MediaFile{ID: domain.NewID[domain.MediaFileID](), Title: title, RootFolder: "/media/movies", Path: "/media/movies/Dune/Dune.mkv"}
	h.library.Put(file, "")

	h.deliver(events.FileImported{MediaFile: file.ID, Title: title})
	h.deliver(events.FileTranscoded{MediaFile: file.ID})
	h.deliver(events.FileRenamed{MediaFile: file.ID, Title: title})

	if got := h.tagged(); !slices.Equal(got, []domain.TitleID{title, title, title}) {
		t.Errorf("tag tasks = %v, want three for the title", got)
	}
}

func TestTagTitleSendsTheOwnersAndIgnoresAGoneTitle(t *testing.T) {
	h := newHarness(t)
	title := h.movieTitle(duneTmdb, true)
	h.own(title, h.requester.User, h.other.User)

	if err := h.service.TagTitle(context.Background(), services.TagTitle{Title: title}); err != nil {
		t.Fatal(err)
	}
	if got := h.jellyfin.tags[duneTmdb]; !slices.Equal(got, slices.Sorted(slices.Values([]domain.UserID{h.requester.User, h.other.User}))) {
		t.Errorf("tags = %v, want both owners", got)
	}

	h.catalog.RemoveTitle(title)
	h.app.Settle() // the library also gets its tags at the start
	h.jellyfin.err = clients.ErrNotInJellyfin
	if err := h.service.TagTitle(context.Background(), services.TagTitle{Title: title}); err != nil {
		t.Errorf("a removed title = %v, want nothing to do", err)
	}
}

func TestTagLibraryGivesTitlesWithoutAnOwnerToTheAdmins(t *testing.T) {
	h := newHarness(t)
	orphan := h.movieTitle(duneTmdb, true)
	owned, _ := h.series(severanceTmdb, [2]int{1, 1})
	h.own(owned, h.requester.User)
	h.app.Settle() // the library also gets its tags at the start
	h.jellyfin.err = clients.ErrJellyfinOff

	if err := h.service.TagLibrary(context.Background()); err != nil {
		t.Fatalf("TagLibrary = %v, want a Jellyfin that is off to need nothing", err)
	}

	if got := h.owners(orphan); !slices.Equal(got, []domain.UserID{h.admin.User}) {
		t.Errorf("orphan owners = %v, want the admin", got)
	}
	if got := h.owners(owned); !slices.Equal(got, []domain.UserID{h.requester.User}) {
		t.Errorf("owned owners = %v, want them unchanged", got)
	}
	want := map[domain.TmdbID][]domain.UserID{duneTmdb: {h.admin.User}, severanceTmdb: {h.requester.User}}
	for _, title := range h.jellyfin.library {
		if !slices.Equal(title.Owners, want[title.Tmdb]) {
			t.Errorf("tags for %d = %v, want %v", title.Tmdb, title.Owners, want[title.Tmdb])
		}
	}
}

func TestARemovedTitleForgetsItsOwners(t *testing.T) {
	h := newHarness(t)
	title, _ := availableMovie(t, h)

	h.deliver(events.TitleRemoved{Title: title, DeleteFiles: true})

	if got := h.owners(title); len(got) != 0 {
		t.Errorf("owners = %v, want none", got)
	}
}

func TestRemovingATitleAlsoDeletesTheUsersPendingRequestsForIt(t *testing.T) {
	h := newHarness(t)
	title, _ := h.series(severanceTmdb, [2]int{1, 1})
	h.catalog.PutEpisode(domain.Episode{ID: domain.NewID[domain.EpisodeID](), Title: title, Season: 2, Number: 1, Released: true})
	h.own(title, h.requester.User)
	pending := h.create(h.requester, seasons(severanceTmdb, 2))

	if rec := h.do(http.MethodDelete, libraryPath+string(title), nil, h.requester); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d: %s", rec.Code, rec.Body)
	}

	if _, err := h.repo.Request(context.Background(), pending.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("the pending request is still there: %v", err)
	}
	cancelled := published[events.RequestCancelled](h)
	if len(cancelled) != 1 || cancelled[0].Request != pending.ID {
		t.Errorf("RequestCancelled = %+v, want one for the pending request", cancelled)
	}
}

func TestASeriesAnAdminStoppedMonitoringStillNeedsApproval(t *testing.T) {
	h := newHarness(t)
	title, _ := h.series(severanceTmdb, [2]int{1, 1})
	stopped, err := h.app.Get[*repositories.CatalogRepository]().Title(context.Background(), title)
	if err != nil {
		t.Fatal(err)
	}
	stopped.Monitored = false
	h.catalog.PutTitle(stopped)

	if got := h.create(h.requester, seasons(severanceTmdb, 1)); got.Status != domain.StatusPending {
		t.Errorf("request for an unmonitored series = %+v, want it to wait for an admin", got)
	}
}
