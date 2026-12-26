package live_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const livePath = "/api" + controllers.Path

type fixture struct {
	t                               *testing.T
	app                             *apptest.App
	admin, requester, stranger      domain.Principal
	myRequest, otherRequest         domain.RequestID
	myTitle, otherTitle, quietTitle domain.TitleID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		t:            t,
		admin:        domain.Principal{User: domain.NewID[domain.UserID](), Admin: true},
		requester:    domain.Principal{User: domain.NewID[domain.UserID]()},
		stranger:     domain.Principal{User: domain.NewID[domain.UserID]()},
		myRequest:    domain.NewID[domain.RequestID](),
		otherRequest: domain.NewID[domain.RequestID](),
		myTitle:      domain.NewID[domain.TitleID](),
		otherTitle:   domain.NewID[domain.TitleID](),
		quietTitle:   domain.NewID[domain.TitleID](),
	}
	f.app = apptest.New(t, providers.NewFileGate, fakes.NewTMDB, func(base *services.Base, gate *providers.FileGate) *controllers.LiveController {
		return controllers.NewLiveController(services.NewRequestService(base, nil), gate)
	})
	requests := seeds.NewRequests(t, f.app.DB())
	requests.PutRequest(domain.Request{ID: f.myRequest, User: f.requester.User, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &f.myTitle, Status: domain.StatusProcessing})
	requests.PutRequest(domain.Request{ID: f.otherRequest, User: f.stranger.User, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &f.otherTitle, Status: domain.StatusProcessing})
	return f
}

// connect opens the live connection of a user, and tells it what the page shows.
func (f *fixture) connect(user domain.Principal, searches ...dtos.WatchedSearch) *gussettest.Live {
	f.t.Helper()
	screen := f.app.As(user).Live(livePath)
	screen.Emit[gusset.None](controllers.WatchEvent, dtos.Watch{Searches: searches})
	return screen
}

func count[E domain.Message](screen *gussettest.Live) int {
	var zero E
	return len(screen.Events[E](zero.Type()))
}

func TestEachUserGetsOnlyTheEventsThatTheyCanSee(t *testing.T) {
	const adminOnly, all, own, mine = "admin only", "admin and all requests", "admin and owner", "admin, owner and all requests"
	see := map[string]struct{ requester, viewer bool }{
		adminOnly: {false, false}, all: {false, true}, own: {true, false}, mine: {true, true},
	}
	cases := []struct {
		name  string
		event func(*fixture) domain.Message
		count func(*gussettest.Live) int
		want  string
	}{
		{"own request", func(f *fixture) domain.Message {
			return events.RequestAvailable{Request: f.myRequest, User: f.requester.User, Title: f.otherTitle}
		}, count[events.RequestAvailable], mine},
		{"request of another user for the same title", func(f *fixture) domain.Message {
			return events.RequestAvailable{Request: f.otherRequest, User: f.stranger.User, Title: f.myTitle}
		}, count[events.RequestAvailable], all},
		{"title that a request changed", func(f *fixture) domain.Message {
			return events.MonitoringChanged{Title: f.myTitle, RequestID: &f.myRequest}
		}, count[events.MonitoringChanged], mine},
		{"requested title", func(f *fixture) domain.Message { return events.ItemAvailable{Title: f.myTitle} }, count[events.ItemAvailable], mine},
		{"requested title of another user", func(f *fixture) domain.Message { return events.ItemAvailable{Title: f.otherTitle} }, count[events.ItemAvailable], all},
		{"title without a request", func(f *fixture) domain.Message { return events.ItemAvailable{Title: f.quietTitle} }, count[events.ItemAvailable], adminOnly},
		{"own issue", func(f *fixture) domain.Message {
			return events.IssueReported{Title: f.quietTitle, User: f.requester.User}
		}, count[events.IssueReported], own},
		{"issue of another user", func(f *fixture) domain.Message {
			return events.IssueReported{Title: f.myTitle, User: f.stranger.User}
		}, count[events.IssueReported], adminOnly},
		{"event about no title", func(*fixture) domain.Message {
			return events.ServiceHealthChanged{Service: domain.ServiceTMDB}
		}, count[events.ServiceHealthChanged], adminOnly},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			viewer := domain.Principal{User: domain.NewID[domain.UserID](), Permissions: domain.Permissions{ViewOthersRequests: true}}
			admin, requester, all := f.connect(f.admin), f.connect(f.requester), f.connect(viewer)

			f.app.Deliver(t, tc.event(f))

			if tc.count(admin) != 1 {
				t.Error("the admin does not get the event")
			}
			if got := tc.count(requester) == 1; got != see[tc.want].requester {
				t.Errorf("the requester gets the event: %v, want %s", got, tc.want)
			}
			if got := tc.count(all) == 1; got != see[tc.want].viewer {
				t.Errorf("the user who sees all requests gets the event: %v, want %s", got, tc.want)
			}
		})
	}
}

func TestANotificationReachesOnlyItsUser(t *testing.T) {
	f := newFixture(t)
	viewer := f.stranger
	viewer.Permissions.ViewOthersRequests = true
	admin, requester, other := f.connect(f.admin), f.connect(f.requester), f.connect(viewer)

	f.app.Deliver(t, events.NotificationCreated{User: f.requester.User, Title: "mine"})
	f.app.Deliver(t, events.NotificationCreated{User: f.admin.User, Title: "for the admin"})

	for name, tc := range map[string]struct {
		screen *gussettest.Live
		want   string
	}{"admin": {admin, "for the admin"}, "requester": {requester, "mine"}, "other user": {other, ""}} {
		got := ""
		for _, n := range tc.screen.Events[events.NotificationCreated](events.TypeNotificationCreated) {
			got += n.Title
		}
		if got != tc.want {
			t.Errorf("%s gets the notifications %q, want %q", name, got, tc.want)
		}
	}
}

func TestSearchResultsReachOnlyTheConnectionsThatWatchTheSearch(t *testing.T) {
	f := newFixture(t)
	manager := f.requester
	manager.Permissions.ManageFiles = true
	mine := dtos.WatchedSearch{Search: domain.NewID[domain.SearchID](), Title: f.myTitle}
	theirs := dtos.WatchedSearch{Search: domain.NewID[domain.SearchID](), Title: f.otherTitle}
	// The search of the other title, under the name of a title that the manager can see.
	disguised := dtos.WatchedSearch{Search: theirs.Search, Title: f.myTitle}
	watching, idle := f.connect(f.admin, mine, theirs), f.connect(f.admin)
	managing, quiet := f.connect(manager, mine, disguised), f.connect(manager)

	publish := func() {
		for _, s := range []dtos.WatchedSearch{mine, theirs} {
			f.app.Deliver(t, events.SearchResultsReceived{Search: s.Search, Title: s.Title})
			f.app.Deliver(t, events.SearchCompleted{Search: s.Search, Title: s.Title})
		}
	}
	publish()
	for name, tc := range map[string]struct {
		screen *gussettest.Live
		want   int
	}{"admin who watches": {watching, 2}, "admin who does not watch": {idle, 0}, "manager who watches": {managing, 1}, "manager who does not watch": {quiet, 0}} {
		results, completed := count[events.SearchResultsReceived](tc.screen), count[events.SearchCompleted](tc.screen)
		if results != tc.want || completed != tc.want {
			t.Errorf("%s gets %d results and %d ends, want %d", name, results, completed, tc.want)
		}
	}

	watching.Emit[gusset.None](controllers.WatchEvent, dtos.Watch{})
	publish()
	if got := count[events.SearchResultsReceived](watching); got != 2 {
		t.Errorf("the admin has %d results after the dialog closed, want the 2 old ones", got)
	}
}

func TestAUserWatchesOnlyTheSearchesOfTitlesThatTheyManage(t *testing.T) {
	f := newFixture(t)
	manager := f.requester
	manager.Permissions.ManageFiles = true
	search := domain.NewID[domain.SearchID]()

	f.connect(manager).Fails("forbidden", controllers.WatchEvent, dtos.Watch{Searches: []dtos.WatchedSearch{{Search: search, Title: f.otherTitle}}})
	f.connect(f.requester).Fails("forbidden", controllers.WatchEvent, dtos.Watch{Searches: []dtos.WatchedSearch{{Search: search, Title: f.myTitle}}})

	manager.Permissions.ViewOthersRequests = true
	f.connect(manager, dtos.WatchedSearch{Search: search, Title: f.otherTitle})
}

func TestAChangeOfTheAccessEndsTheConnectionsOfTheUser(t *testing.T) {
	f := newFixture(t)
	requester, admin := f.connect(f.requester), f.connect(f.admin)

	f.app.Deliver(t, events.AccessChanged{User: f.requester.User})

	if !requester.Closed() {
		t.Error("the user of the change is still connected")
	}
	if admin.Closed() {
		t.Error("the change ended the connection of a different user")
	}
}

// A refused connection is an answer of Socket.IO, so this test sends its packets with long-polling.
func TestAVisitorCannotConnect(t *testing.T) {
	f := newFixture(t)
	visitor, endpoint := f.app.Visitor().Root(), livePath+"/?EIO=4&transport=polling"
	var open struct {
		Sid string `json:"sid"`
	}
	if err := json.Unmarshal(visitor.Do(http.MethodGet, endpoint, nil).Body.Bytes()[1:], &open); err != nil {
		t.Fatal(err)
	}
	endpoint += "&sid=" + open.Sid
	visitor.Send(httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader("40")))
	if answer := visitor.Do(http.MethodGet, endpoint, nil).Body.String(); !strings.HasPrefix(answer, "44") || !strings.Contains(answer, "unauthorized") {
		t.Errorf("the server answers %s, want a refused connection", answer)
	}
}
