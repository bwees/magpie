package flows_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	acquisitionfakes "magpie/internal/acquisition/fakes"
	"magpie/internal/app"
	"magpie/internal/domain"
	"magpie/internal/platform/config"
	"magpie/internal/platform/restart"
	"magpie/internal/requests"
	requestsapi "magpie/internal/requests/api"

	"github.com/bwees/gusset"
)

func TestTheApplicationStartsAndIsReady(t *testing.T) {
	h := start(t, app.New(&restart.Request{}))

	if rec := h.admin.Do(http.MethodGet, "/readyz", nil); rec.Code != http.StatusOK {
		t.Errorf("readyz = %d: %s", rec.Code, rec.Body)
	}
	// An app without connections has only one job that fails.
	if gaveUp := h.GaveUp(); len(gaveUp) != 1 || gaveUp[0].Handler != "acquisition.IndexerSync" {
		t.Errorf("gave up = %+v, want only the indexer sync", gaveUp)
	}
}

// failingHandler refuses every approval, next to the real handlers of that event.
type failingHandler struct{}

func (*failingHandler) RegisterHandlers(h *gusset.Handlers) {
	h.Event(func(context.Context, requestsapi.RequestApproved) error {
		return errors.New("this handler always fails")
	})
}

func TestAnErrorOfAnEventHandlerUndoesTheChangeOfThePublisher(t *testing.T) {
	h := start(t, func(c config.Config) gusset.App {
		a := app.New(&restart.Request{})(c)
		a.Modules = append(a.Modules, gusset.Module{Name: "flows", Layers: gusset.Layers{
			"service": {func() *failingHandler { return &failingHandler{} }},
		}})
		return a
	}, acquisitionfakes.NewProwlarr())
	h.signInAsAdmin()

	h.send[gusset.None](h.admin, http.StatusInternalServerError, http.MethodPost, requestsPath,
		requests.CreateRequestRequest{Kind: domain.MediaKindMovie, TmdbID: duneTmdb, Scope: requestsapi.ScopeMovie})

	if list := h.admin.Get[requests.RequestListResponse](requestsPath, nil); list.Total != 0 {
		t.Errorf("requests = %+v, want none", list.Items)
	}
	if events := h.Events[requestsapi.RequestCreated](); len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}
