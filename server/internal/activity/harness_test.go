package activity

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acquisitiontest "magpie/internal/acquisition/api/contracttest"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	catalogtest "magpie/internal/catalog/api/contracttest"
	"magpie/internal/domain"
	identitytest "magpie/internal/identity/api/contracttest"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	requeststest "magpie/internal/requests/api/contracttest"
	transcodetest "magpie/internal/transcode/api/contracttest"
)

const (
	movieName  = "Dune"
	seriesName = "Severance"
)

// harness runs Activity's service, handlers and routes against a migrated temp database, with in-memory Readers
// of the other contexts.
type harness struct {
	t           *testing.T
	app         *apptest.App
	db          *db.DB
	catalog     *catalogtest.Fake
	requests    *requeststest.Fake
	identity    *identitytest.Fake
	acquisition *acquisitiontest.Fake
	transcode   *transcodetest.Fake
	sender      *sender
	repo        *Repository
	service     *Service

	// seenChanges and seenSends are how many the test has read.
	seenChanges, seenSends int
}

// sender accepts URLs starting with validScheme and records what it sends. The fake in activity/fakes
// can't be used here: it imports this package.
type sender struct {
	mu       sync.Mutex
	failures []error
	sent     []Message
}

const validScheme = "ntfy://"

func (s *sender) Validate(raw string) error {
	if !strings.HasPrefix(raw, validScheme) || len(raw) == len(validScheme) {
		return ErrInvalidURL
	}
	return nil
}

// failNext makes the next sends fail with errs, in order.
func (s *sender) failNext(errs ...error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures = append(s.failures, errs...)
}

func (s *sender) Send(_ context.Context, raw string, m Message) error {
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

func (s *sender) messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t:           t,
		catalog:     catalogtest.NewFake(catalogtest.Fixture{}),
		requests:    requeststest.NewFake(requeststest.Fixture{}),
		identity:    identitytest.NewFake(identitytest.Fixture{}),
		acquisition: acquisitiontest.NewFake(acquisitiontest.Fixture{}),
		transcode:   transcodetest.NewFake(transcodetest.Fixture{}),
		sender:      &sender{},
	}
	h.app = apptest.New(t, []db.MigrationSet{Migrations()},
		NewRepository, NewLiveProgress, NewService, NewController,
		apptest.Value(h.catalog), apptest.Value(h.requests), apptest.Value(h.identity), apptest.Value(h.acquisition),
		apptest.Value(h.transcode), apptest.Value(h.sender),
	)
	h.db, h.repo, h.service = h.app.DB(), h.app.Get[*Repository](), h.app.Get[*Service]()
	return h
}

// sends returns the sends queued since the last call.
func (h *harness) sends() []SendNotification {
	all := h.app.Jobs[SendNotification]()
	sends := all[h.seenSends:]
	h.seenSends = len(all)
	return sends
}

// movie adds a movie to the catalog fake and returns its ID.
func (h *harness) movie() domain.TitleID {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(catalogapi.Title{ID: id, Kind: domain.MediaKindMovie, Name: movieName})
	return id
}

// series adds a series with the given episodes (season, number pairs) to the catalog fake.
func (h *harness) series(numbering ...[2]int) (domain.TitleID, []domain.EpisodeID) {
	id := domain.NewID[domain.TitleID]()
	h.catalog.PutTitle(catalogapi.Title{ID: id, Kind: domain.MediaKindSeries, Name: seriesName})
	episodes := make([]domain.EpisodeID, 0, len(numbering))
	for _, n := range numbering {
		episode := domain.NewID[domain.EpisodeID]()
		h.catalog.PutEpisode(catalogapi.Episode{ID: episode, Title: id, Season: n[0], Number: n[1]})
		episodes = append(episodes, episode)
	}
	return id, episodes
}

// deliver publishes an event of another context, and waits for the jobs.
func (h *harness) deliver(m domain.Message) {
	h.t.Helper()
	h.app.Deliver(h.t, m)
}

func (h *harness) pipeline(title domain.TitleID) []api.PipelineRow {
	h.t.Helper()
	rows, err := h.repo.Pipeline(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

// row returns the only pipeline row of a movie.
func (h *harness) row(title domain.TitleID) api.PipelineRow {
	h.t.Helper()
	rows := h.pipeline(title)
	if len(rows) != 1 {
		h.t.Fatalf("title has %d pipeline rows, want 1", len(rows))
	}
	return rows[0]
}

func (h *harness) timeline(title domain.TitleID) []api.TimelineEntry {
	h.t.Helper()
	entries, err := h.repo.Timeline(context.Background(), title, api.Page{})
	if err != nil {
		h.t.Fatal(err)
	}
	return entries
}

func (h *harness) history() []api.TimelineEntry {
	h.t.Helper()
	entries, err := h.repo.History(context.Background(), HistoryFilter{}, api.Page{Limit: api.MaxPageLimit})
	if err != nil {
		h.t.Fatal(err)
	}
	return entries
}

func (h *harness) attention() []api.AttentionItem {
	h.t.Helper()
	items, err := h.repo.Attention(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return items
}

// attentionChanges returns the AttentionChanged events published since the last call.
func (h *harness) attentionChanges() []api.AttentionChanged {
	all := h.app.Events[api.AttentionChanged]()
	changes := all[h.seenChanges:]
	h.seenChanges = len(all)
	return changes
}

// ago returns a time d before now.
func (h *harness) ago(d time.Duration) time.Time {
	return h.app.Now().UTC().Add(-d)
}
