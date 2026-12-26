package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"magpie/internal/catalog"
	"magpie/internal/catalog/fakes"
	"magpie/internal/domain"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

const (
	posterPath   = "/poster.jpg"
	backdropPath = "/backdrop.jpg"
	posterWidth  = 400
	posterHeight = 600

	releaseClock            = "catalog.Service.RunReleaseClock"
	movieRefresh            = "catalog.Service.RefreshMovies"
	continuingSeriesRefresh = "catalog.Service.RefreshContinuingSeries"
	endedSeriesRefresh      = "catalog.Service.RefreshEndedSeries"
)

// startOfTest is the time when each application starts.
var startOfTest = time.Date(2035, time.January, 1, 12, 0, 0, 0, time.UTC)

// eventLog keeps the types of all events in their order.
type eventLog struct{ types []string }

func (l *eventLog) RegisterHandlers(h *gusset.Handlers) { h.AnyEvent(l.record) }

func (l *eventLog) record(_ context.Context, event any) error {
	if m, ok := event.(domain.Message); ok {
		l.types = append(l.types, m.Type())
	}
	return nil
}

type harness struct {
	t       *testing.T
	app     *apptest.App
	db      *db.DB
	tmdb    *fakes.TMDB
	service *catalog.Service
	repo    *catalog.Repository
	store   *settings.Store
	log     *eventLog
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, tmdb: fakes.NewTMDB(), log: &eventLog{}}
	h.app = apptest.New(t, []db.MigrationSet{catalog.Migrations()},
		catalog.NewRepository, catalog.NewImageCache, catalog.NewService, catalog.NewController, catalog.NewScanReviewController,
		apptest.Value(h.tmdb), apptest.Value(h.log),
	)
	h.db, h.repo, h.service, h.store = h.app.DB(), h.app.Get[*catalog.Repository](), h.app.Get[*catalog.Service](), h.app.Get[*settings.Store]()
	h.tmdb.PutImage(posterPath, testJPEG(t, posterWidth, posterHeight))
	h.tmdb.PutImage(backdropPath, testJPEG(t, posterHeight, posterWidth))
	return h
}

// deliver publishes an event of another context, and waits for the jobs.
func (h *harness) deliver(m domain.Message) {
	h.t.Helper()
	h.app.Deliver(h.t, m)
}

// run starts a schedule now, and waits for its end.
func (h *harness) run(schedule string) {
	h.t.Helper()
	if err := h.app.Get[*gusset.Jobs]().RunSchedule(context.Background(), schedule); err != nil {
		h.t.Fatal(err)
	}
	h.app.Settle()
}

// events lists every published event of one type, in publish order.
func events[T domain.Message](h *harness) []T { return h.app.Events[T]() }

type cachedImage struct {
	LocalPath string
	FetchedAt time.Time
}

func (h *harness) image(title domain.TitleID, kind string) cachedImage {
	h.t.Helper()
	var img cachedImage
	err := h.db.Conn(context.Background()).Table("catalog_images").Select("local_path, fetched_at").
		Where("title_id = ? AND kind = ?", title, kind).Take(&img).Error
	if err != nil {
		h.t.Fatal(err)
	}
	return img
}

func (h *harness) ageImage(title domain.TitleID, kind string, fetchedAt time.Time) {
	h.t.Helper()
	err := h.db.Write(context.Background(), func(ctx context.Context) error {
		return h.db.Conn(ctx).Table("catalog_images").Where("title_id = ? AND kind = ?", title, kind).Update("fetched_at", fetchedAt).Error
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) request(method, path string, body any, principal *domain.Principal) *httptest.ResponseRecorder {
	h.t.Helper()
	if principal == nil {
		return h.app.Visitor().Root().Do(method, path, body)
	}
	return h.app.As(*principal).Do(method, path, body)
}

var (
	admin     = &domain.Principal{User: domain.NewID[domain.UserID](), Admin: true}
	requester = &domain.Principal{User: domain.NewID[domain.UserID]()}
)

func testJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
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
