package requests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	acquisitiontest "magpie/internal/acquisition/api/contracttest"
	catalogapi "magpie/internal/catalog/api"
	catalogtest "magpie/internal/catalog/api/contracttest"
	"magpie/internal/domain"
	identityapi "magpie/internal/identity/api"
	identitytest "magpie/internal/identity/api/contracttest"
	librarytest "magpie/internal/library/api/contracttest"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/requests/api"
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

// harness runs Requests' service, handlers and HTTP routes against a migrated temp database, with
// in-memory Identity, Catalog and Acquisition Readers.
type harness struct {
	t           *testing.T
	app         *apptest.App
	db          *db.DB
	repo        *Repository
	service     *Service
	identity    *identitytest.Fake
	catalog     *catalogtest.Fake
	acquisition *acquisitiontest.Fake
	library     *librarytest.Fake
	jellyfin    *fakeJellyfin

	admin, requester, other domain.Principal
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t:        t,
		identity: identitytest.NewFake(identitytest.Fixture{}),
		catalog:  catalogtest.NewFake(catalogtest.Fixture{}),
		acquisition: acquisitiontest.NewFake(acquisitiontest.Fixture{
			Profiles:       []acquisitionapi.Profile{{ID: defaultProfile, Name: string(defaultProfile)}, {ID: otherProfile, Name: string(otherProfile)}},
			DefaultProfile: defaultProfile,
		}),
		library:   librarytest.NewFake(librarytest.Fixture{}),
		jellyfin:  &fakeJellyfin{},
		admin:     domain.Principal{User: domain.NewID[domain.UserID](), Admin: true},
		requester: domain.Principal{User: domain.NewID[domain.UserID]()},
		other:     domain.Principal{User: domain.NewID[domain.UserID]()},
	}
	h.putUser(h.admin, adminName, identityapi.RoleAdmin, identityapi.Permissions{})
	h.putUser(h.requester, requesterName, identityapi.RoleRequester, identityapi.Permissions{})
	h.putUser(h.other, otherName, identityapi.RoleRequester, identityapi.Permissions{})
	h.app = apptest.New(t, []db.MigrationSet{Migrations()},
		NewRepository, NewService, NewController,
		apptest.Value(h.identity), apptest.Value(h.catalog), apptest.Value(h.acquisition), apptest.Value(h.library), apptest.Value(h.jellyfin),
	)
	h.db, h.repo, h.service = h.app.DB(), h.app.Get[*Repository](), h.app.Get[*Service]()
	return h
}

func (h *harness) putUser(p domain.Principal, name string, role identityapi.Role, perms identityapi.Permissions) {
	h.identity.Put(identityapi.User{ID: p.User, Username: name, DisplayName: name, Role: role, Permissions: perms})
}

// grant gives a requester toggles in Identity and on their principal, as the session middleware would.
func (h *harness) grant(p *domain.Principal, name string, perms identityapi.Permissions) {
	p.Permissions = perms
	h.putUser(*p, name, identityapi.RoleRequester, perms)
}

func (h *harness) do(method, path string, body any, p domain.Principal) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.app.As(p).Do(method, path, body)
}

// create posts a request and decodes the response; it fails the test on an error status.
func (h *harness) create(p domain.Principal, body CreateRequestRequest) RequestResponse {
	h.t.Helper()
	return decode[RequestResponse](h.t, h.do(http.MethodPost, requestsPath, body, p))
}

// approve approves a pending request as the admin, with the default profile.
func (h *harness) approve(id domain.RequestID) RequestResponse {
	h.t.Helper()
	return decode[RequestResponse](h.t, h.do(http.MethodPost, requestsPath+"/{id}/approve", RequestByID{ID: id}, h.admin))
}

func (h *harness) list(query string, p domain.Principal) RequestListResponse {
	h.t.Helper()
	return decode[RequestListResponse](h.t, h.do(http.MethodGet, requestsPath+query, nil, p))
}

func movie(tmdb domain.TmdbID) CreateRequestRequest {
	return CreateRequestRequest{Kind: domain.MediaKindMovie, TmdbID: tmdb, Scope: api.ScopeMovie}
}

func seasons(tmdb domain.TmdbID, numbers ...int) CreateRequestRequest {
	return CreateRequestRequest{Kind: domain.MediaKindSeries, TmdbID: tmdb, Scope: api.ScopeSeasons, Seasons: numbers}
}

func wholeSeries(tmdb domain.TmdbID) CreateRequestRequest {
	return CreateRequestRequest{Kind: domain.MediaKindSeries, TmdbID: tmdb, Scope: api.ScopeAllSeasons}
}

// tagged lists the Titles of the tag jobs, in order.
func (h *harness) tagged() []domain.TitleID {
	titles := []domain.TitleID{}
	for _, job := range h.app.Jobs[TagTitle]() {
		titles = append(titles, job.Title)
	}
	return titles
}

// fakeJellyfin keeps the last tags each call set, by TMDB ID.
type fakeJellyfin struct {
	mu      sync.Mutex
	tags    map[domain.TmdbID][]domain.UserID
	library []TitleTags
	err     error
}

func (f *fakeJellyfin) TagTitle(_ context.Context, t TitleTags) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tags == nil {
		f.tags = map[domain.TmdbID][]domain.UserID{}
	}
	f.tags[t.Tmdb] = slices.Sorted(slices.Values(t.Owners))
	return f.err
}

func (f *fakeJellyfin) TagLibrary(_ context.Context, titles []TitleTags) error {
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
	h.catalog.PutTitle(catalogapi.Title{ID: id, Kind: domain.MediaKindSeries, External: domain.ExternalIDs{Tmdb: tmdb}, Monitored: true})
	episodes := make([]domain.EpisodeID, 0, len(numbering))
	for _, n := range numbering {
		episode := domain.NewID[domain.EpisodeID]()
		h.catalog.PutEpisode(catalogapi.Episode{ID: episode, Title: id, Season: n[0], Number: n[1], Monitored: true, Released: true})
		episodes = append(episodes, episode)
	}
	return id, episodes
}

func (h *harness) movieTitle(tmdb domain.TmdbID, monitored bool) domain.TitleID {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(catalogapi.Title{ID: id, Kind: domain.MediaKindMovie, External: domain.ExternalIDs{Tmdb: tmdb}, Monitored: monitored, Released: true})
	return id
}

// own puts the Title in the users' libraries.
func (h *harness) own(title domain.TitleID, users ...domain.UserID) {
	h.t.Helper()
	err := h.db.Write(context.Background(), func(ctx context.Context) error {
		_, err := h.repo.addOwners(ctx, title, users)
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

func (h *harness) request(id domain.RequestID) api.Request {
	h.t.Helper()
	r, err := h.repo.Request(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *harness) items(id domain.RequestID) []itemRow {
	h.t.Helper()
	var rows []itemRow
	if err := h.db.Conn(context.Background()).Where("request_id = ?", id).Find(&rows).Error; err != nil {
		h.t.Fatal(err)
	}
	return rows
}

// events lists every published event of one type, in publish order.
func events[T domain.Message](h *harness) []T { return h.app.Events[T]() }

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
