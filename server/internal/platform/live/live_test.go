package live

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	activityapi "magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	identityapi "magpie/internal/identity/api"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/access"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	requestsapi "magpie/internal/requests/api"
	requeststest "magpie/internal/requests/api/contracttest"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const livePath = "/api" + Path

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
	requests := requeststest.NewFake(requeststest.Fixture{Requests: []requestsapi.Request{
		{ID: f.myRequest, User: f.requester.User, Title: &f.myTitle, Status: requestsapi.StatusProcessing},
		{ID: f.otherRequest, User: f.stranger.User, Title: &f.otherTitle, Status: requestsapi.StatusProcessing},
	}})
	f.app = apptest.New(t, []db.MigrationSet{}, NewController, access.NewFileGate, apptest.Value(requests))
	return f
}

// connect opens the live connection of a user, and tells it what the page shows.
func (f *fixture) connect(user domain.Principal, searches ...WatchedSearch) *gussettest.Live {
	f.t.Helper()
	screen := f.app.As(user).Live(livePath)
	screen.Emit[gusset.None](WatchEvent, Watch{Searches: searches})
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
			return requestsapi.RequestAvailable{Request: f.myRequest, User: f.requester.User, Title: f.otherTitle}
		}, count[requestsapi.RequestAvailable], mine},
		{"request of another user for the same title", func(f *fixture) domain.Message {
			return requestsapi.RequestAvailable{Request: f.otherRequest, User: f.stranger.User, Title: f.myTitle}
		}, count[requestsapi.RequestAvailable], all},
		{"title that a request changed", func(f *fixture) domain.Message {
			return catalogapi.MonitoringChanged{Title: f.myTitle, RequestID: &f.myRequest}
		}, count[catalogapi.MonitoringChanged], mine},
		{"requested title", func(f *fixture) domain.Message { return libraryapi.ItemAvailable{Title: f.myTitle} }, count[libraryapi.ItemAvailable], mine},
		{"requested title of another user", func(f *fixture) domain.Message { return libraryapi.ItemAvailable{Title: f.otherTitle} }, count[libraryapi.ItemAvailable], all},
		{"title without a request", func(f *fixture) domain.Message { return libraryapi.ItemAvailable{Title: f.quietTitle} }, count[libraryapi.ItemAvailable], adminOnly},
		{"own issue", func(f *fixture) domain.Message {
			return requestsapi.IssueReported{Title: f.quietTitle, User: f.requester.User}
		}, count[requestsapi.IssueReported], own},
		{"issue of another user", func(f *fixture) domain.Message {
			return requestsapi.IssueReported{Title: f.myTitle, User: f.stranger.User}
		}, count[requestsapi.IssueReported], adminOnly},
		{"event about no title", func(*fixture) domain.Message {
			return platformapi.ServiceHealthChanged{Service: platformapi.ServiceTMDB}
		}, count[platformapi.ServiceHealthChanged], adminOnly},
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

	f.app.Deliver(t, activityapi.NotificationCreated{User: f.requester.User, Title: "mine"})
	f.app.Deliver(t, activityapi.NotificationCreated{User: f.admin.User, Title: "for the admin"})

	for name, tc := range map[string]struct {
		screen *gussettest.Live
		want   string
	}{"admin": {admin, "for the admin"}, "requester": {requester, "mine"}, "other user": {other, ""}} {
		got := ""
		for _, n := range tc.screen.Events[activityapi.NotificationCreated](activityapi.TypeNotificationCreated) {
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
	mine := WatchedSearch{Search: domain.NewID[domain.SearchID](), Title: f.myTitle}
	theirs := WatchedSearch{Search: domain.NewID[domain.SearchID](), Title: f.otherTitle}
	// The search of the other title, under the name of a title that the manager can see.
	disguised := WatchedSearch{Search: theirs.Search, Title: f.myTitle}
	watching, idle := f.connect(f.admin, mine, theirs), f.connect(f.admin)
	managing, quiet := f.connect(manager, mine, disguised), f.connect(manager)

	publish := func() {
		for _, s := range []WatchedSearch{mine, theirs} {
			f.app.Deliver(t, acquisitionapi.SearchResultsReceived{Search: s.Search, Title: s.Title})
			f.app.Deliver(t, acquisitionapi.SearchCompleted{Search: s.Search, Title: s.Title})
		}
	}
	publish()
	for name, tc := range map[string]struct {
		screen *gussettest.Live
		want   int
	}{"admin who watches": {watching, 2}, "admin who does not watch": {idle, 0}, "manager who watches": {managing, 1}, "manager who does not watch": {quiet, 0}} {
		results, completed := count[acquisitionapi.SearchResultsReceived](tc.screen), count[acquisitionapi.SearchCompleted](tc.screen)
		if results != tc.want || completed != tc.want {
			t.Errorf("%s gets %d results and %d ends, want %d", name, results, completed, tc.want)
		}
	}

	watching.Emit[gusset.None](WatchEvent, Watch{})
	publish()
	if got := count[acquisitionapi.SearchResultsReceived](watching); got != 2 {
		t.Errorf("the admin has %d results after the dialog closed, want the 2 old ones", got)
	}
}

func TestAUserWatchesOnlyTheSearchesOfTitlesThatTheyManage(t *testing.T) {
	f := newFixture(t)
	manager := f.requester
	manager.Permissions.ManageFiles = true
	search := domain.NewID[domain.SearchID]()

	f.connect(manager).Fails("forbidden", WatchEvent, Watch{Searches: []WatchedSearch{{Search: search, Title: f.otherTitle}}})
	f.connect(f.requester).Fails("forbidden", WatchEvent, Watch{Searches: []WatchedSearch{{Search: search, Title: f.myTitle}}})

	manager.Permissions.ViewOthersRequests = true
	f.connect(manager, WatchedSearch{Search: search, Title: f.otherTitle})
}

func TestAChangeOfTheAccessEndsTheConnectionsOfTheUser(t *testing.T) {
	f := newFixture(t)
	requester, admin := f.connect(f.requester), f.connect(f.admin)

	f.app.Deliver(t, identityapi.AccessChanged{User: f.requester.User})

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
