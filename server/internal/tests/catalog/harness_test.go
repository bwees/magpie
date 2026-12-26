package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

const (
	posterPath   = "/poster.jpg"
	backdropPath = "/backdrop.jpg"
	posterWidth  = 400
	posterHeight = 600

	releaseClock            = "services.CatalogService.RunReleaseClock"
	movieRefresh            = "services.CatalogService.RefreshMovies"
	continuingSeriesRefresh = "services.CatalogService.RefreshContinuingSeries"
	endedSeriesRefresh      = "services.CatalogService.RefreshEndedSeries"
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
	db      *database.DB
	tmdb    *fakes.TMDB
	service *services.CatalogService
	repo    *repositories.CatalogRepository
	store   *settings.Store
	log     *eventLog
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, tmdb: fakes.NewTMDB(), log: &eventLog{}}
	h.app = apptest.New(t, services.NewCatalogService, controllers.NewCatalogController, controllers.NewScanReviewController,
		apptest.Value(h.tmdb), apptest.Value(h.log),
	)
	h.db, h.repo, h.service, h.store = h.app.DB(), h.app.Get[*repositories.CatalogRepository](), h.app.Get[*services.CatalogService](), h.app.Get[*settings.Store]()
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

func (h *harness) image(title domain.TitleID, kind string) models.ImageRow {
	h.t.Helper()
	img, err := database.Tables(context.Background(), h.db).Images.FindKey(context.Background(), string(title), kind)
	if err != nil {
		h.t.Fatal(err)
	}
	return *img
}

func (h *harness) ageImage(title domain.TitleID, kind string, fetchedAt time.Time) {
	h.t.Helper()
	img := h.image(title, kind)
	img.FetchedAt = fetchedAt
	err := h.db.Write(context.Background(), func(ctx context.Context) error { return h.repo.SaveImage(ctx, img) })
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

// idSource is where a title's TVDB and IMDb IDs came from.
func (h *harness) idSource(title domain.TitleID) string {
	h.t.Helper()
	row, err := h.repo.TitleRow(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return row.ExternalIDSource
}

func (h *harness) titleProfile(id domain.TitleID) domain.ProfileID {
	h.t.Helper()
	title, err := h.repo.Title(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return title.Profile
}

func (h *harness) reviewRows() []dtos.ScanReviewResponse {
	h.t.Helper()
	rec := h.request(http.MethodGet, "/api/catalog/scan-review", nil, admin)
	return decodeJSON[[]dtos.ScanReviewResponse](h.t, rec)
}

func (h *harness) episodes(title domain.TitleID) []domain.Episode {
	h.t.Helper()
	episodes, err := h.repo.Episodes(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return episodes
}

func (h *harness) view(title domain.TitleID) services.TitleView {
	h.t.Helper()
	view, err := h.service.Title(context.Background(), title)
	if err != nil {
		h.t.Fatal(err)
	}
	return view
}

func (h *harness) episodeByNumber(ctx context.Context, title domain.TitleID, season, number int) (domain.Episode, error) {
	episodes, err := h.repo.Episodes(ctx, title)
	for _, e := range episodes {
		if e.Season == season && e.Number == number {
			return e, err
		}
	}
	return domain.Episode{}, errors.Join(err, apperr.ErrNotFound)
}
