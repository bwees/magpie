package request_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/services"
)

// Seed requests #1.
func TestRequesterWithoutAutoApproveWaitsForApproval(t *testing.T) {
	h := newHarness(t)

	got := h.create(h.requester, movie(duneTmdb))

	if got.Status != domain.StatusPending || got.ProfileID != defaultProfile || got.Requester.DisplayName != requesterName {
		t.Errorf("request = %+v, want PENDING with the default profile", got)
	}
	created := published[events.RequestCreated](h)
	if len(created) != 1 || created[0].Request != got.ID || created[0].User != h.requester.User || created[0].Tmdb != duneTmdb {
		t.Errorf("RequestCreated = %+v", created)
	}
	if approved := published[events.RequestApproved](h); len(approved) != 0 {
		t.Errorf("RequestApproved = %+v, want none", approved)
	}
}

// Seed requests #2.
func TestAutoApproveMoviesApprovesAMovieAtOnce(t *testing.T) {
	h := newHarness(t)
	h.grant(&h.requester, requesterName, domain.Permissions{AutoApproveMovies: true})

	got := h.create(h.requester, movie(duneTmdb))

	if got.Status != domain.StatusApproved {
		t.Errorf("status = %s, want APPROVED", got.Status)
	}
	approved := published[events.RequestApproved](h)
	want := events.RequestApproved{
		Request: got.ID, User: h.requester.User, Kind: domain.MediaKindMovie, Tmdb: duneTmdb, Scope: domain.ScopeMovie,
		Seasons: []int{}, Profile: defaultProfile, Auto: true, ApprovedBy: h.requester.User,
	}
	if len(approved) != 1 || !reflect.DeepEqual(approved[0], want) {
		t.Errorf("RequestApproved = %+v, want %+v", approved, want)
	}
	if created := published[events.RequestCreated](h); len(created) != 0 {
		t.Errorf("RequestCreated = %+v, want none for an auto-approved request", created)
	}
}

func TestAdminRequestsAreApprovedAtOnce(t *testing.T) {
	h := newHarness(t)

	got := h.create(h.admin, wholeSeries(severanceTmdb))

	approved := published[events.RequestApproved](h)
	if got.Status != domain.StatusApproved || len(approved) != 1 || !approved[0].Auto || approved[0].ApprovedBy != h.admin.User {
		t.Errorf("request = %+v, RequestApproved = %+v", got, approved)
	}
}

// Seed requests #3.
func TestAutoApproveMoviesDoesNotApproveSeries(t *testing.T) {
	h := newHarness(t)
	h.grant(&h.requester, requesterName, domain.Permissions{AutoApproveMovies: true})

	got := h.create(h.requester, seasons(severanceTmdb, 2, 1, 2))

	if got.Status != domain.StatusPending {
		t.Errorf("status = %s, want PENDING", got.Status)
	}
	if !slices.Equal(got.Seasons, []int{1, 2}) {
		t.Errorf("seasons = %v, want them sorted without repeats", got.Seasons)
	}
}

// Seed requests #4.
func TestAdminApprovesWithAnotherProfile(t *testing.T) {
	h := newHarness(t)
	pending := h.create(h.requester, movie(duneTmdb))

	rec := h.do(http.MethodPost, requestsPath+"/"+string(pending.ID)+"/approve", dtos.ApproveRequestRequest{ProfileID: ptr(otherProfile)}, h.admin)
	got := decode[dtos.RequestResponse](t, rec)

	if got.Status != domain.StatusApproved || got.ProfileID != otherProfile || got.DecidedBy == nil || *got.DecidedBy != h.admin.User {
		t.Errorf("request = %+v", got)
	}
	approved := published[events.RequestApproved](h)
	if len(approved) != 1 || approved[0].Profile != otherProfile || approved[0].ApprovedBy != h.admin.User || approved[0].Auto {
		t.Errorf("RequestApproved = %+v, want profile %s approved by the admin", approved, otherProfile)
	}
}

func TestApproveWithoutAProfileUsesTheDefaultAndRefusesUnknownProfiles(t *testing.T) {
	h := newHarness(t)
	pending := h.create(h.requester, movie(duneTmdb))
	h.acquisition.SetDefaultProfile(otherProfile)
	approvePath := requestsPath + "/" + string(pending.ID) + "/approve"

	if rec := h.do(http.MethodPost, approvePath, dtos.ApproveRequestRequest{ProfileID: ptr(domain.ProfileID("missing"))}, h.admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown profile = %d, want 400", rec.Code)
	}
	got := decode[dtos.RequestResponse](t, h.do(http.MethodPost, approvePath, dtos.ApproveRequestRequest{}, h.admin))
	if got.ProfileID != otherProfile {
		t.Errorf("profile = %s, want the current default %s", got.ProfileID, otherProfile)
	}
	if rec := h.do(http.MethodPost, approvePath, dtos.ApproveRequestRequest{}, h.admin); rec.Code != http.StatusConflict {
		t.Errorf("approving twice = %d, want 409", rec.Code)
	}
}

func TestOnlyAdminsDecide(t *testing.T) {
	h := newHarness(t)
	pending := h.create(h.requester, movie(duneTmdb))
	path := requestsPath + "/" + string(pending.ID)

	for _, action := range []string{"/approve", "/decline", "/retry"} {
		if rec := h.do(http.MethodPost, path+action, struct{}{}, h.requester); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a requester = %d, want 403", action, rec.Code)
		}
	}
}

func TestDeclineKeepsTheReasonAndPublishesRequestDeclined(t *testing.T) {
	h := newHarness(t)
	pending := h.create(h.requester, movie(duneTmdb))

	got := decode[dtos.RequestResponse](t, h.do(http.MethodPost, requestsPath+"/"+string(pending.ID)+"/decline", dtos.DeclineRequestRequest{Reason: "Not in 4K"}, h.admin))

	if got.Status != domain.StatusDeclined || got.DeclineReason != "Not in 4K" {
		t.Errorf("request = %+v", got)
	}
	declined := published[events.RequestDeclined](h)
	if len(declined) != 1 || declined[0] != (events.RequestDeclined{Request: pending.ID, User: h.requester.User, Reason: "Not in 4K"}) {
		t.Errorf("RequestDeclined = %+v", declined)
	}
	again := h.create(h.other, movie(duneTmdb))
	if again.Status != domain.StatusPending {
		t.Errorf("a declined request still blocks new ones: %+v", again)
	}
}

// Seed requests #5.
func TestDuplicateRequestIsAConflict(t *testing.T) {
	h := newHarness(t)
	existing := h.create(h.requester, movie(duneTmdb))

	rec := h.do(http.MethodPost, requestsPath, movie(duneTmdb), h.requester)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	problem := apptest.Problem(t, rec)
	if problem.Code != domain.ErrAlreadyRequested.Code {
		t.Errorf("problem = %+v, want already_requested", problem)
	}
	if got := h.create(h.other, movie(duneTmdb)); got.Status != domain.StatusPending || got.ID == existing.ID {
		t.Errorf("another user's request = %+v, want a new pending request", got)
	}
}

func TestSeasonRequestsOnlyConflictWhenCovered(t *testing.T) {
	h := newHarness(t)
	h.create(h.requester, seasons(severanceTmdb, 1, 2))

	if rec := h.do(http.MethodPost, requestsPath, seasons(severanceTmdb, 2), h.requester); rec.Code != http.StatusConflict {
		t.Errorf("season 2 again = %d, want 409", rec.Code)
	}
	if got := h.create(h.other, seasons(severanceTmdb, 2)); got.Status != domain.StatusPending {
		t.Errorf("season 2 by another user = %+v, want a new request", got)
	}
	if got := h.create(h.requester, seasons(severanceTmdb, 2, 3)); got.Status != domain.StatusPending {
		t.Errorf("seasons 2 and 3 = %+v, want a new request", got)
	}
	if got := h.create(h.other, wholeSeries(severanceTmdb)); got.Status != domain.StatusPending {
		t.Errorf("whole series = %+v, want a new request", got)
	}
	if rec := h.do(http.MethodPost, requestsPath, seasons(severanceTmdb, 7), h.other); rec.Code != http.StatusConflict {
		t.Errorf("any season after a whole-series request = %d, want 409", rec.Code)
	}
}

func TestAMonitoredScopeJoinsAtOnceAndConflictsForAnOwner(t *testing.T) {
	h := newHarness(t)
	dune := h.movieTitle(duneTmdb, true)
	h.series(severanceTmdb, [2]int{1, 1}, [2]int{1, 2})
	h.own(dune, h.other.User)

	if got := h.create(h.requester, movie(duneTmdb)); got.Status != domain.StatusApproved {
		t.Errorf("monitored movie for a new owner = %+v, want approved at once", got)
	}
	if rec := h.do(http.MethodPost, requestsPath, movie(duneTmdb), h.other); rec.Code != http.StatusConflict || apptest.Problem(t, rec).Code != domain.ErrAlreadyMonitored.Code {
		t.Errorf("monitored movie for its owner = %d: %s", rec.Code, rec.Body)
	}
	if got := h.create(h.requester, seasons(severanceTmdb, 1)); got.Status != domain.StatusApproved {
		t.Errorf("monitored season = %+v, want approved at once", got)
	}
	if got := h.create(h.other, seasons(severanceTmdb, 2)); got.Status != domain.StatusPending {
		t.Errorf("a season Catalog doesn't monitor yet = %+v", got)
	}
}

func TestWholeSeriesIsMonitoredWithoutItsSpecials(t *testing.T) {
	h := newHarness(t)
	title, _ := h.series(severanceTmdb, [2]int{1, 1})
	h.catalog.PutEpisode(domain.Episode{ID: domain.NewID[domain.EpisodeID](), Title: title, Season: services.SpecialsSeason, Number: 1})

	if got := h.create(h.requester, wholeSeries(severanceTmdb)); got.Status != domain.StatusPending {
		t.Errorf("whole series without new seasons monitored = %+v, want a new request", got)
	}
	tracked, err := h.app.Get[*repositories.CatalogRepository]().Title(context.Background(), title)
	if err != nil {
		t.Fatal(err)
	}
	tracked.MonitorFutureSeasons = true
	h.catalog.PutTitle(tracked)
	if got := h.create(h.other, wholeSeries(severanceTmdb)); got.Status != domain.StatusApproved {
		t.Errorf("whole series already monitored = %+v, want approved at once", got)
	}
}

func TestARemovedTitlesRequestNoLongerBlocksANewOne(t *testing.T) {
	h := newHarness(t)
	first := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &first.ID, Origin: domain.OriginRequest})
	h.catalog.RemoveTitle(title)

	if got := h.create(h.requester, movie(duneTmdb)); got.Status != domain.StatusPending {
		t.Errorf("request after the Title was removed = %+v", got)
	}
}

func TestInvalidScopesAreRejected(t *testing.T) {
	h := newHarness(t)
	for name, body := range map[string]dtos.CreateRequestRequest{
		"movie with seasons":     {Kind: domain.MediaKindMovie, TmdbID: duneTmdb, Scope: domain.ScopeSeasons, Seasons: []int{1}},
		"series as a movie":      {Kind: domain.MediaKindSeries, TmdbID: severanceTmdb, Scope: domain.ScopeMovie},
		"seasons without any":    seasons(severanceTmdb),
		"negative season":        seasons(severanceTmdb, -1),
		"whole series + seasons": {Kind: domain.MediaKindSeries, TmdbID: severanceTmdb, Scope: domain.ScopeAllSeasons, Seasons: []int{1}},
		"no TMDB ID":             movie(0),
	} {
		if rec := h.do(http.MethodPost, requestsPath, body, h.requester); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}
}

// Seed requests #6.
func TestTitleAddedLinksTheRequestAndBuildsItemsInScope(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, seasons(severanceTmdb, 2))
	title, episodes := h.series(severanceTmdb, [2]int{1, 1}, [2]int{2, 1}, [2]int{2, 2}, [2]int{2, 3})
	h.catalog.PutEpisode(domain.Episode{ID: domain.NewID[domain.EpisodeID](), Title: title, Season: 2, Number: 4, Monitored: true})

	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &got.ID, Origin: domain.OriginRequest})

	request := h.request(got.ID)
	if request.Status != domain.StatusProcessing || request.Title == nil || *request.Title != title {
		t.Errorf("request = %+v, want PROCESSING linked to the Title", request)
	}
	if request.TotalItems != 3 || request.AvailableItems != 0 {
		t.Errorf("items = %d/%d, want the 3 released season-2 episodes", request.AvailableItems, request.TotalItems)
	}
	if items := h.items(got.ID); slices.ContainsFunc(items, func(i *models.ItemRow) bool { return *i.EpisodeID == episodes[0] }) {
		t.Errorf("items %+v include season 1", items)
	}
}

func TestMovieTitleAddedBuildsOneItem(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)

	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &got.ID, Origin: domain.OriginRequest})

	items := h.items(got.ID)
	if len(items) != 1 || items[0].EpisodeID != nil {
		t.Errorf("items = %+v, want one item without an episode", items)
	}
}

// Seed requests #7.
func TestTitleAddedTwiceDoesNotDuplicateItems(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)
	added := events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &got.ID, Origin: domain.OriginRequest}

	h.deliver(added)
	h.deliver(added)

	if items := h.items(got.ID); len(items) != 1 {
		t.Errorf("items = %+v, want one", items)
	}
}

func TestMonitoringChangedLinksARequestForATrackedTitle(t *testing.T) {
	h := newHarness(t)
	title, _ := h.series(severanceTmdb, [2]int{1, 1}, [2]int{2, 1})
	got := h.create(h.admin, wholeSeries(severanceTmdb))

	h.deliver(events.MonitoringChanged{Title: title, RequestID: &got.ID})

	if request := h.request(got.ID); request.Status != domain.StatusProcessing || request.TotalItems != 2 {
		t.Errorf("request = %+v, want PROCESSING with both episodes", request)
	}
}

func TestNewlyWantedEpisodesExtendOpenRequests(t *testing.T) {
	h := newHarness(t)
	title, _ := h.series(severanceTmdb, [2]int{1, 1})
	whole := h.create(h.admin, wholeSeries(severanceTmdb))
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &whole.ID, Origin: domain.OriginRequest})

	released := domain.NewID[domain.EpisodeID]()
	h.catalog.PutEpisode(domain.Episode{ID: released, Title: title, Season: 1, Number: 2, Monitored: true, Released: true})
	h.deliver(events.WantedReleased{Title: title, Episodes: []domain.EpisodeID{released}})
	h.deliver(events.WantedReleased{Title: title, Episodes: []domain.EpisodeID{released}})

	if request := h.request(whole.ID); request.TotalItems != 2 {
		t.Errorf("items = %d, want the released episode added once", request.TotalItems)
	}
}

func TestAddedItemMakesAnAvailableRequestPartialAgain(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series(severanceTmdb, [2]int{1, 1})
	whole := h.create(h.admin, wholeSeries(severanceTmdb))
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &whole.ID, Origin: domain.OriginRequest})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes, JellyfinItem: "jf-1"})

	h.catalog.PutEpisode(domain.Episode{ID: domain.NewID[domain.EpisodeID](), Title: title, Season: 1, Number: 2, Monitored: true, Released: true})
	h.deliver(events.MonitoringChanged{Title: title})

	if request := h.request(whole.ID); request.Status != domain.StatusPartiallyAvailable {
		t.Errorf("status = %s, want PARTIALLY_AVAILABLE", request.Status)
	}
}

// Seed requests #8.
func TestItemAvailableMarksOnlyItemsInScope(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, seasons(severanceTmdb, 2))
	var numbering [][2]int
	for season := 1; season <= 2; season++ {
		for number := 1; number <= 10; number++ {
			numbering = append(numbering, [2]int{season, number})
		}
	}
	title, episodes := h.series(severanceTmdb, numbering...)
	seasonOne, seasonTwo := episodes[:10], episodes[10:]
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &got.ID, Origin: domain.OriginRequest})

	h.deliver(events.ItemAvailable{Title: title, Episodes: slices.Concat(seasonTwo[:4], seasonOne[:3]), JellyfinItem: "jf-1"})

	request := h.request(got.ID)
	if request.Status != domain.StatusPartiallyAvailable || request.AvailableItems != 4 || request.TotalItems != 10 {
		t.Errorf("request = %s %d/%d, want PARTIALLY_AVAILABLE 4/10", request.Status, request.AvailableItems, request.TotalItems)
	}
	if available := published[events.RequestAvailable](h); len(available) != 0 {
		t.Errorf("RequestAvailable = %+v, want none yet", available)
	}
}

// Seed requests #9.
func TestTheLastItemMakesTheRequestAvailableOnce(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.requester, seasons(severanceTmdb, 1))
	h.approve(got.ID)
	title, episodes := h.series(severanceTmdb, [2]int{1, 1}, [2]int{1, 2}, [2]int{1, 3})
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &got.ID, Origin: domain.OriginRequest})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes[:2], JellyfinItem: "jf-1"})

	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes[2:], JellyfinItem: "jf-2"})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes[2:], JellyfinItem: "jf-2"})

	request := h.request(got.ID)
	if request.Status != domain.StatusAvailable || request.AvailableItems != 3 {
		t.Errorf("request = %s %d/%d, want AVAILABLE 3/3", request.Status, request.AvailableItems, request.TotalItems)
	}
	want := events.RequestAvailable{Request: got.ID, User: h.requester.User, Title: title}
	if available := published[events.RequestAvailable](h); len(available) != 1 || available[0] != want {
		t.Errorf("RequestAvailable = %+v, want once %+v", available, want)
	}
}

func TestAnAvailableMovieMakesItsRequestAvailable(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &got.ID, Origin: domain.OriginRequest})

	h.deliver(events.ItemAvailable{Title: title, Episodes: []domain.EpisodeID{}, JellyfinItem: "jf-movie"})

	if request := h.request(got.ID); request.Status != domain.StatusAvailable || request.AvailableItems != 1 {
		t.Errorf("request = %s %d/%d, want AVAILABLE 1/1", request.Status, request.AvailableItems, request.TotalItems)
	}
	if available := published[events.RequestAvailable](h); len(available) != 1 {
		t.Errorf("RequestAvailable = %+v, want once", available)
	}
}

func TestItemAvailableBeforeTheRequestIsLinkedChangesNothing(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)

	h.deliver(events.ItemAvailable{Title: title, Episodes: []domain.EpisodeID{}, JellyfinItem: "jf-movie"})

	if request := h.request(got.ID); request.Status != domain.StatusApproved {
		t.Errorf("status = %s, want APPROVED until Catalog links the Title", request.Status)
	}
}

// Seed requests #10.
func TestANewEpisodeReopensAnAvailableRequestWithoutASecondRequestAvailable(t *testing.T) {
	h := newHarness(t)
	title, episodes := h.series(severanceTmdb, [2]int{1, 1})
	whole := h.create(h.admin, wholeSeries(severanceTmdb))
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindSeries, RequestID: &whole.ID, Origin: domain.OriginRequest})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes, JellyfinItem: "jf-1"})

	released := domain.NewID[domain.EpisodeID]()
	h.catalog.PutEpisode(domain.Episode{ID: released, Title: title, Season: 1, Number: 2, Monitored: true, Released: true})
	h.deliver(events.WantedReleased{Title: title, Episodes: []domain.EpisodeID{released}})
	if request := h.request(whole.ID); request.Status != domain.StatusPartiallyAvailable {
		t.Fatalf("status = %s, want PARTIALLY_AVAILABLE after a new episode", request.Status)
	}

	h.deliver(events.ItemAvailable{Title: title, Episodes: []domain.EpisodeID{released}, JellyfinItem: "jf-2"})

	if request := h.request(whole.ID); request.Status != domain.StatusAvailable {
		t.Errorf("status = %s, want AVAILABLE again", request.Status)
	}
	if available := published[events.RequestAvailable](h); len(available) != 1 {
		t.Errorf("RequestAvailable = %+v, want it only the first time", available)
	}
}

func TestEventsForUnknownRequestsAreIgnored(t *testing.T) {
	h := newHarness(t)
	unknown := domain.NewID[domain.RequestID]()

	h.deliver(events.TitleAdded{Title: domain.NewID[domain.TitleID](), RequestID: &unknown})
	h.deliver(events.TitleAddFailed{RequestID: &unknown, Reason: events.TitleAddFailedTmdbNotFound})
}

// Seed requests #11.
func TestFailedTitleAddCanBeRetried(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))

	h.deliver(events.TitleAddFailed{Tmdb: duneTmdb, Kind: domain.MediaKindMovie, RequestID: &got.ID, Reason: events.TitleAddFailedTmdbNotFound})

	failed := decode[dtos.RequestResponse](t, h.do(http.MethodGet, requestsPath+"/"+string(got.ID), nil, h.admin))
	if failed.Status != domain.StatusFailed || failed.FailureReason != events.TitleAddFailedTmdbNotFound {
		t.Fatalf("request = %+v, want FAILED with the reason", failed)
	}

	retried := decode[dtos.RequestResponse](t, h.do(http.MethodPost, requestsPath+"/"+string(got.ID)+"/retry", nil, h.admin))

	if retried.Status != domain.StatusApproved || retried.FailureReason != "" {
		t.Errorf("request = %+v, want APPROVED", retried)
	}
	if approved := published[events.RequestApproved](h); len(approved) != 2 || approved[1].Request != got.ID {
		t.Errorf("RequestApproved = %+v, want it published again", approved)
	}
	if rec := h.do(http.MethodPost, requestsPath+"/"+string(got.ID)+"/retry", nil, h.admin); rec.Code != http.StatusConflict {
		t.Errorf("retrying an approved request = %d, want 409", rec.Code)
	}
}

// Seed requests #12.
func TestRequestersListOnlyTheirOwnRequests(t *testing.T) {
	h := newHarness(t)
	mine := h.create(h.requester, movie(duneTmdb))
	theirs := h.create(h.other, wholeSeries(severanceTmdb))

	got := h.list("", h.requester)

	if len(got.Items) != 1 || got.Items[0].ID != mine.ID || got.Total != 1 {
		t.Errorf("list = %+v, want only their own request", got)
	}
	if rec := h.do(http.MethodGet, requestsPath+"?userId="+string(h.other.User), nil, h.requester); rec.Code != http.StatusForbidden {
		t.Errorf("listing another user's requests = %d, want 403", rec.Code)
	}
	if rec := h.do(http.MethodGet, requestsPath+"/"+string(theirs.ID), nil, h.requester); rec.Code != http.StatusNotFound {
		t.Errorf("reading another user's request = %d, want 404", rec.Code)
	}

	h.grant(&h.requester, requesterName, domain.Permissions{ViewOthersRequests: true})
	if all := h.list("", h.requester); len(all.Items) != 2 {
		t.Errorf("with view others' requests = %+v, want both", all)
	}
}

func TestListFiltersByStatusAndCountsEveryStatus(t *testing.T) {
	h := newHarness(t)
	h.create(h.requester, movie(duneTmdb))
	h.create(h.other, seasons(severanceTmdb, 1))
	h.create(h.admin, seasons(severanceTmdb, 2))

	got := h.list("?status=PENDING&count=true", h.admin)

	if got.Total != 2 || len(got.Items) != 0 {
		t.Errorf("pending count = %+v, want total 2 without items", got)
	}
	counts := map[domain.RequestStatus]int{}
	for _, c := range got.Counts {
		counts[c.Status] = c.Count
	}
	if len(got.Counts) != len(domain.RequestStatus("").Values()) || counts[domain.StatusPending] != 2 || counts[domain.StatusApproved] != 1 {
		t.Errorf("counts = %+v", got.Counts)
	}
	approved := h.list("?status=APPROVED&status=PROCESSING", h.admin)
	if len(approved.Items) != 1 || approved.Items[0].Requester.DisplayName != adminName {
		t.Errorf("approved = %+v", approved.Items)
	}
	if rec := h.do(http.MethodGet, requestsPath+"?status=SOMETHING", nil, h.admin); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown status = %d, want 400", rec.Code)
	}
}

func TestListByTitle(t *testing.T) {
	h := newHarness(t)
	got := h.create(h.admin, movie(duneTmdb))
	title := h.movieTitle(duneTmdb, true)
	h.deliver(events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, RequestID: &got.ID, Origin: domain.OriginRequest})
	h.create(h.requester, wholeSeries(severanceTmdb))

	list := h.list("?titleId="+string(title), h.admin)

	if len(list.Items) != 1 || list.Items[0].ID != got.ID {
		t.Errorf("list = %+v, want the request linked to the Title", list.Items)
	}
}

func TestRequesterCancelsTheirOwnPendingRequest(t *testing.T) {
	h := newHarness(t)
	mine := h.create(h.requester, movie(duneTmdb))
	path := requestsPath + "/" + string(mine.ID)

	if rec := h.do(http.MethodDelete, path, nil, h.other); rec.Code != http.StatusForbidden {
		t.Errorf("cancel by another user = %d, want 403", rec.Code)
	}
	if rec := h.do(http.MethodDelete, path, nil, h.requester); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel = %d: %s", rec.Code, rec.Body)
	}
	if rec := h.do(http.MethodGet, path, nil, h.requester); rec.Code != http.StatusNotFound {
		t.Errorf("cancelled request = %d, want 404", rec.Code)
	}
	cancelled := published[events.RequestCancelled](h)
	if len(cancelled) != 1 || cancelled[0] != (events.RequestCancelled{Request: mine.ID, User: h.requester.User}) {
		t.Errorf("RequestCancelled = %+v", cancelled)
	}

	approved := h.create(h.admin, movie(duneTmdb))
	if rec := h.do(http.MethodDelete, requestsPath+"/"+string(approved.ID), nil, h.admin); rec.Code != http.StatusConflict {
		t.Errorf("cancelling an approved request = %d, want 409", rec.Code)
	}
}
