package request_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/skudra-go/ant"
)

const (
	requestsPath   = "/api/requests"
	duneTmdb       = domain.TmdbID(974576)
	severanceTmdb  = domain.TmdbID(95396)
	contentType    = "Content-Type"
	jsonType       = "application/json"
	adminName      = "Admin"
	requesterName  = "Alice"
	otherName      = "Bob"
	defaultProfile = domain.ProfileID("1080p")
	otherProfile   = domain.ProfileID("2160p")
)

// harness runs the request service, its handlers and its routes.
type harness struct {
	t           *testing.T
	app         *apptest.App
	db          *database.DB
	repo        *repositories.RequestRepository
	service     *services.RequestService
	identity    *seeds.Users
	catalog     *seeds.Catalog
	acquisition *seeds.Acquisition
	library     *seeds.Library
	jellyfin    *fakeJellyfin

	admin, requester, other domain.Principal
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	jellyfin := &fakeJellyfin{}
	app := apptest.New(t, services.NewRequestService, controllers.NewRequestController, apptest.Value(jellyfin), apptest.Value(fakes.NewTMDB()))
	h := &harness{
		t: t, app: app, db: app.DB(),
		repo: app.Get[*repositories.RequestRepository](), service: app.Get[*services.RequestService](),
		identity: seeds.NewUsers(t, app.DB()), catalog: seeds.NewCatalog(t, app.DB()),
		acquisition: seeds.NewAcquisition(t, app.DB()), library: seeds.NewLibrary(t, app.DB()),
		jellyfin:  jellyfin,
		admin:     domain.Principal{User: domain.NewID[domain.UserID](), Admin: true},
		requester: domain.Principal{User: domain.NewID[domain.UserID]()},
		other:     domain.Principal{User: domain.NewID[domain.UserID]()},
	}
	h.putUser(h.admin, adminName, domain.RoleAdmin, domain.Permissions{})
	h.putUser(h.requester, requesterName, domain.RoleRequester, domain.Permissions{})
	h.putUser(h.other, otherName, domain.RoleRequester, domain.Permissions{})
	for _, id := range []domain.ProfileID{defaultProfile, otherProfile} {
		h.acquisition.PutProfile(domain.Profile{ID: id, Name: string(id)})
	}
	h.acquisition.SetDefaultProfile(defaultProfile)
	return h
}

func (h *harness) putUser(p domain.Principal, name string, role domain.Role, perms domain.Permissions) {
	h.identity.Put(domain.User{ID: p.User, Username: name, DisplayName: name, Role: role, Permissions: perms})
}

// grant gives a requester toggles in Identity and on their principal, as the session middleware would.
func (h *harness) grant(p *domain.Principal, name string, perms domain.Permissions) {
	p.Permissions = perms
	h.putUser(*p, name, domain.RoleRequester, perms)
}

func (h *harness) do(method, path string, body any, p domain.Principal) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.app.As(p).Do(method, path, body)
}

// create posts a request and decodes the response; it fails the test on an error status.
func (h *harness) create(p domain.Principal, body dtos.CreateRequestRequest) dtos.RequestResponse {
	h.t.Helper()
	return decode[dtos.RequestResponse](h.t, h.do(http.MethodPost, requestsPath, body, p))
}

// approve approves a pending request as the admin, with the default profile.
func (h *harness) approve(id domain.RequestID) dtos.RequestResponse {
	h.t.Helper()
	return decode[dtos.RequestResponse](h.t, h.do(http.MethodPost, requestsPath+"/{id}/approve", dtos.RequestByID{ID: id}, h.admin))
}

func (h *harness) list(query string, p domain.Principal) dtos.RequestListResponse {
	h.t.Helper()
	return decode[dtos.RequestListResponse](h.t, h.do(http.MethodGet, requestsPath+query, nil, p))
}

func movie(tmdb domain.TmdbID) dtos.CreateRequestRequest {
	return dtos.CreateRequestRequest{Kind: domain.MediaKindMovie, TmdbID: tmdb, Scope: domain.ScopeMovie}
}

func seasons(tmdb domain.TmdbID, numbers ...int) dtos.CreateRequestRequest {
	return dtos.CreateRequestRequest{Kind: domain.MediaKindSeries, TmdbID: tmdb, Scope: domain.ScopeSeasons, Seasons: numbers}
}

func wholeSeries(tmdb domain.TmdbID) dtos.CreateRequestRequest {
	return dtos.CreateRequestRequest{Kind: domain.MediaKindSeries, TmdbID: tmdb, Scope: domain.ScopeAllSeasons}
}

// tagged lists the Titles of the tag jobs, in order.
func (h *harness) tagged() []domain.TitleID {
	titles := []domain.TitleID{}
	for _, job := range h.app.Jobs[services.TagTitle]() {
		titles = append(titles, job.Title)
	}
	return titles
}

// fakeJellyfin keeps the last tags each call set, by TMDB ID.
type fakeJellyfin struct {
	mu      sync.Mutex
	tags    map[domain.TmdbID][]domain.UserID
	library []clients.TitleTags
	err     error
}

func (f *fakeJellyfin) TagTitle(_ context.Context, t clients.TitleTags) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tags == nil {
		f.tags = map[domain.TmdbID][]domain.UserID{}
	}
	f.tags[t.Tmdb] = slices.Sorted(slices.Values(t.Owners))
	return f.err
}

func (f *fakeJellyfin) TagLibrary(_ context.Context, titles []clients.TitleTags) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.library = titles
	return f.err
}

// deliver publishes an event of another context, and waits for the jobs.
func (h *harness) deliver(m domain.Message) {
	h.t.Helper()
	h.app.Deliver(h.t, m)
}

// series adds a tracked series with the given (season, number) episodes, all monitored and released.
func (h *harness) series(tmdb domain.TmdbID, numbering ...[2]int) (domain.TitleID, []domain.EpisodeID) {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(domain.Title{ID: id, Kind: domain.MediaKindSeries, External: domain.ExternalIDs{Tmdb: tmdb}, Monitored: true})
	episodes := make([]domain.EpisodeID, 0, len(numbering))
	for _, n := range numbering {
		episode := domain.NewID[domain.EpisodeID]()
		h.catalog.PutEpisode(domain.Episode{ID: episode, Title: id, Season: n[0], Number: n[1], Monitored: true, Released: true})
		episodes = append(episodes, episode)
	}
	return id, episodes
}

func (h *harness) movieTitle(tmdb domain.TmdbID, monitored bool) domain.TitleID {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(domain.Title{ID: id, Kind: domain.MediaKindMovie, External: domain.ExternalIDs{Tmdb: tmdb}, Monitored: monitored, Released: true})
	return id
}

// own puts the Title in the users' libraries.
func (h *harness) own(title domain.TitleID, users ...domain.UserID) {
	h.t.Helper()
	err := h.db.Write(context.Background(), func(ctx context.Context) error {
		_, err := h.repo.AddOwners(ctx, title, users)
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) owners(title domain.TitleID) []domain.UserID {
	h.t.Helper()
	owners, err := h.repo.Owners(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return slices.Sorted(slices.Values(owners))
}

func (h *harness) request(id domain.RequestID) domain.Request {
	h.t.Helper()
	r, err := h.repo.Request(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *harness) items(id domain.RequestID) []*models.ItemRow {
	h.t.Helper()
	rows, err := database.Tables(context.Background(), h.db).RequestItems.Where(ant.Eq(&models.RequestItems.RequestID, id)).All(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

// published lists every published event of one type, in publish order.
func published[T domain.Message](h *harness) []T { return h.app.Events[T]() }

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body, err)
	}
	return v
}

func ptr[T any](v T) *T {
	return &v
}

func (h *harness) issuePath(id domain.IssueID, action string) string {
	return issuesPath + "/" + string(id) + action
}

// reportingRequester lets the requester report issues.
func (h *harness) reportingRequester() {
	h.grant(&h.requester, requesterName, domain.Permissions{ReportIssues: true})
}

// report files an issue as p and fails the test on an error status.
func (h *harness) report(p domain.Principal, title domain.TitleID, episode *domain.EpisodeID) dtos.IssueResponse {
	h.t.Helper()
	body := dtos.ReportIssueRequest{TitleID: title, EpisodeID: episode, Kind: domain.IssueKindAudio, Text: issueText}
	rec := h.do(http.MethodPost, issuesPath, body, p)
	if rec.Code != http.StatusCreated {
		h.t.Fatalf("report = %d: %s", rec.Code, rec.Body)
	}
	return decode[dtos.IssueResponse](h.t, rec)
}

func (h *harness) act(id domain.IssueID, action string, waitingRemoved bool) int {
	h.t.Helper()
	return h.do(http.MethodPost, h.issuePath(id, "/actions"), dtos.IssueActionRequest{Action: action, WaitingRemoved: waitingRemoved}, h.admin).Code
}

func (h *harness) issue(id domain.IssueID) domain.Issue {
	h.t.Helper()
	i, err := h.repo.Issue(h.t.Context(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return i
}

// episodeIssue is an open issue by the requester on the first episode of a two-episode series.
func (h *harness) episodeIssue() (dtos.IssueResponse, domain.TitleID, []domain.EpisodeID) {
	h.t.Helper()
	h.reportingRequester()
	title, episodes := h.series(severanceTmdb, [2]int{1, 1}, [2]int{1, 2})
	return h.report(h.requester, title, &episodes[0]), title, episodes
}

func (h *harness) waitingDownload(title domain.TitleID, episodes ...domain.EpisodeID) domain.Download {
	d := domain.Download{
		ID: domain.NewID[domain.DownloadID](), Title: title, Episodes: episodes, ReleaseName: waitingRelease,
		State: domain.DownloadStateImportPendingUser,
	}
	h.acquisition.PutDownload(d)
	return d
}
