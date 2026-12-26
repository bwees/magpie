package activity_test

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
)

// visible returns what the service shows: open, not snoozed, not muted, with tiers.
func (h *harness) visible() []domain.AttentionItem {
	h.t.Helper()
	items, err := h.service.Attention(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return items
}

func (h *harness) only(items []domain.AttentionItem) domain.AttentionItem {
	h.t.Helper()
	if len(items) != 1 {
		h.t.Fatalf("items = %+v, want one", items)
	}
	return items[0]
}

// dismissOnly dismisses the only visible item and returns its ID.
func (h *harness) dismissOnly() string {
	h.t.Helper()
	id := h.only(h.visible()).ID
	if err := h.service.DismissAttention(context.Background(), id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *harness) assertUndoShowsNothing(id string) {
	h.t.Helper()
	if err := h.service.RestoreAttention(context.Background(), id); err != nil {
		h.t.Fatal(err)
	}
	if items := h.visible(); len(items) != 0 {
		h.t.Errorf("undo brought back %+v, want nothing after the agent came back", items)
	}
}

// serve is a client of the principal, or of a visitor who is not signed in.
func (h *harness) serve(principal *domain.Principal) *gussettest.Client {
	if principal == nil {
		return h.app.Visitor().Root()
	}
	return h.app.As(*principal)
}

const (
	movieName  = "Dune"
	seriesName = "Severance"
)

// harness runs the activity service, its handlers and its routes.
type harness struct {
	t           *testing.T
	app         *apptest.App
	db          *database.DB
	catalog     *seeds.Catalog
	requests    *seeds.Requests
	users       *seeds.Users
	acquisition *seeds.Acquisition
	sender      *sender
	repo        *repositories.ActivityRepository
	service     *services.ActivityService

	// seenChanges and seenSends are how many the test has read.
	seenChanges, seenSends int
}

// sender accepts URLs starting with validScheme and records what it sends.
type sender struct {
	mu       sync.Mutex
	failures []error
	sent     []clients.NotificationMessage
}

const validScheme = "ntfy://"

func (s *sender) Validate(raw string) error {
	if !strings.HasPrefix(raw, validScheme) || len(raw) == len(validScheme) {
		return clients.ErrInvalidURL
	}
	return nil
}

// failNext makes the next sends fail with errs, in order.
func (s *sender) failNext(errs ...error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures = append(s.failures, errs...)
}

func (s *sender) Send(_ context.Context, raw string, m clients.NotificationMessage) error {
	if err := s.Validate(raw); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.failures) > 0 {
		err := s.failures[0]
		s.failures = s.failures[1:]
		return err
	}
	s.sent = append(s.sent, m)
	return nil
}

func (s *sender) messages() []clients.NotificationMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	sender := &sender{}
	app := apptest.New(t, providers.NewLiveProgress, services.NewActivityService, controllers.NewActivityController, apptest.Value(sender), fakes.NewTMDB)
	h := &harness{
		t: t, app: app, db: app.DB(), sender: sender,
		catalog: seeds.NewCatalog(t, app.DB()), requests: seeds.NewRequests(t, app.DB()),
		users: seeds.NewUsers(t, app.DB()), acquisition: seeds.NewAcquisition(t, app.DB()),
		repo: app.Get[*repositories.ActivityRepository](), service: app.Get[*services.ActivityService](),
	}
	return h
}

// sends returns the sends queued since the last call.
func (h *harness) sends() []services.SendNotification {
	all := h.app.Jobs[services.SendNotification]()
	sends := all[h.seenSends:]
	h.seenSends = len(all)
	return sends
}

func (h *harness) movie() domain.TitleID { return h.movieNamed(movieName) }

func (h *harness) movieNamed(name string) domain.TitleID {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(domain.Title{ID: id, Kind: domain.MediaKindMovie, Name: name, External: newTmdbID()})
	return id
}

// newTmdbID is different for each title, as the catalog needs.
func newTmdbID() domain.ExternalIDs {
	return domain.ExternalIDs{Tmdb: domain.TmdbID(rand.Int32())}
}

// series adds a series with the given episodes (season, number pairs).
func (h *harness) series(numbering ...[2]int) (domain.TitleID, []domain.EpisodeID) {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(domain.Title{ID: id, Kind: domain.MediaKindSeries, Name: seriesName, External: newTmdbID()})
	episodes := make([]domain.EpisodeID, 0, len(numbering))
	for _, n := range numbering {
		episode := domain.NewID[domain.EpisodeID]()
		h.catalog.PutEpisode(domain.Episode{ID: episode, Title: id, Season: n[0], Number: n[1]})
		episodes = append(episodes, episode)
	}
	return id, episodes
}

// deliver publishes an event of another context, and waits for the jobs.
func (h *harness) deliver(m domain.Message) {
	h.t.Helper()
	h.app.Deliver(h.t, m)
}

func (h *harness) pipeline(title domain.TitleID) []domain.PipelineRow {
	h.t.Helper()
	rows, err := h.repo.Pipeline(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

// row returns the only pipeline row of a movie.
func (h *harness) row(title domain.TitleID) domain.PipelineRow {
	h.t.Helper()
	rows := h.pipeline(title)
	if len(rows) != 1 {
		h.t.Fatalf("title has %d pipeline rows, want 1", len(rows))
	}
	return rows[0]
}

func (h *harness) timeline(title domain.TitleID) []domain.TimelineEntry {
	h.t.Helper()
	entries, err := h.repo.Timeline(context.Background(), title, false, domain.Page{})
	if err != nil {
		h.t.Fatal(err)
	}
	return entries
}

func (h *harness) history() []domain.TimelineEntry {
	h.t.Helper()
	entries, err := h.repo.History(context.Background(), events.HistoryFilter{}, domain.Page{Limit: domain.MaxPageLimit})
	if err != nil {
		h.t.Fatal(err)
	}
	return entries
}

func (h *harness) attention() []domain.AttentionItem {
	h.t.Helper()
	items, err := h.repo.Attention(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return items
}

// attentionChanges returns the AttentionChanged events published since the last call.
func (h *harness) attentionChanges() []events.AttentionChanged {
	all := h.app.Events[events.AttentionChanged]()
	changes := all[h.seenChanges:]
	h.seenChanges = len(all)
	return changes
}

// ago returns a time d before now.
func (h *harness) ago(d time.Duration) time.Time {
	return h.app.Now().UTC().Add(-d)
}

func (h *harness) user(name string, role domain.Role) domain.Principal {
	id := domain.NewID[domain.UserID]()
	h.users.Put(domain.User{ID: id, Username: name, Role: role})
	return domain.Principal{User: id, Admin: role == domain.RoleAdmin}
}

func (h *harness) admin(name string) domain.Principal {
	return h.user(name, domain.RoleAdmin)
}

func (h *harness) requester(name string) domain.Principal {
	return h.user(name, domain.RoleRequester)
}

func (h *harness) notifications(user domain.Principal) []domain.Notification {
	h.t.Helper()
	notifications, _, err := h.service.Notifications(context.Background(), user.User, false, domain.Page{})
	if err != nil {
		h.t.Fatal(err)
	}
	return notifications
}

// subscribe adds a URL for user subscribed to kinds.
func (h *harness) subscribe(user domain.Principal, kinds ...string) services.NotificationURL {
	h.t.Helper()
	added, err := h.service.AddNotificationURL(context.Background(), user, services.NewNotificationURL{URL: ntfyURL, Kinds: kinds})
	if err != nil {
		h.t.Fatal(err)
	}
	return added
}

// approvedRequest stores an approved request by user for a movie and returns the event that approved it.
func (h *harness) approvedRequest(user domain.Principal, title domain.TitleID) events.RequestApproved {
	request := domain.NewID[domain.RequestID]()
	h.requests.PutRequest(domain.Request{
		ID: request, User: user.User, Kind: domain.MediaKindMovie, Scope: domain.ScopeMovie, Title: &title, Status: domain.StatusApproved,
	})
	return events.RequestApproved{Request: request, User: user.User, Kind: domain.MediaKindMovie}
}

func (h *harness) url(user domain.Principal, id string) services.NotificationURL {
	h.t.Helper()
	urls, err := h.service.NotificationURLs(context.Background(), user)
	if err != nil {
		h.t.Fatal(err)
	}
	i := slices.IndexFunc(urls, func(u services.NotificationURL) bool { return u.ID == id })
	if i < 0 {
		h.t.Fatalf("url %s not found", id)
	}
	return urls[i]
}

func (h *harness) active() []domain.PipelineRow {
	h.t.Helper()
	rows, err := h.repo.ActivePipeline(context.Background(), domain.MaxPageLimit)
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

func (h *harness) repair() {
	h.t.Helper()
	h.app.Enqueue(services.RepairPipeline{})
}

// wantedSeries adds a monitored series. Each episode is wanted unless wanted says otherwise.
func (h *harness) wantedSeries(numbering ...[2]int) (domain.TitleID, []domain.EpisodeID) {
	h.t.Helper()
	title, episodes := h.series(numbering...)
	h.catalog.PutTitle(domain.Title{ID: title, Kind: domain.MediaKindSeries, Name: seriesName, External: newTmdbID(), Monitored: true, Released: true})
	for i, episode := range episodes {
		h.setEpisode(title, episode, numbering[i], true, true)
	}
	return title, episodes
}

func (h *harness) setEpisode(title domain.TitleID, episode domain.EpisodeID, n [2]int, monitored, released bool) {
	h.catalog.PutEpisode(domain.Episode{ID: episode, Title: title, Season: n[0], Number: n[1], Monitored: monitored, Released: released})
}

func (h *harness) putAgent(id domain.AgentID, hostname string) {
	h.t.Helper()
	h.write(func(ctx context.Context) error {
		return database.Tables(ctx, h.db).Agents.Insert(ctx, &models.AgentRow{ID: string(id), Hostname: hostname})
	})
}

func (h *harness) putJob(id domain.JobID, state domain.JobState) {
	h.t.Helper()
	h.write(func(ctx context.Context) error {
		return database.Tables(ctx, h.db).Jobs.Insert(ctx, &models.JobRow{ID: id, Kind: domain.JobKindTranscode, State: state, ExcludedAgents: "[]"})
	})
}

func (h *harness) write(change func(ctx context.Context) error) {
	h.t.Helper()
	if err := h.db.Write(context.Background(), change); err != nil {
		h.t.Fatal(err)
	}
}
