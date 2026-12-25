// Package flows_test boots every module against a temp database and drives the key flows end to end.
package flows_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	acquisitionfakes "magpie/internal/acquisition/fakes"
	"magpie/internal/app"
	"magpie/internal/identity"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/config"
	"magpie/internal/platform/restart"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const (
	// flowWithin bounds a wait for a search or a transcode agent, which work outside the jobs in real time.
	flowWithin = 30 * time.Second
	pollEvery  = 20 * time.Millisecond

	setupAdminPath    = "/api/identity/setup/admin"
	testAdminUsername = "admin"
	testAdminPassword = "flow test admin password"
)

// harness is the whole app with a browser. The browser is the local admin's after signInAsAdmin.
type harness struct {
	*apptest.App
	t     *testing.T
	admin *gussettest.Client
}

// boot starts the whole app on a temp data dir. Each fake replaces the adapter with its methods. Prowlarr has no
// indexers, because the sync at the start gives up without a connection.
func boot(t *testing.T, fakes ...any) *harness {
	t.Helper()
	return start(t, app.New(&restart.Request{}), append(fakes, acquisitionfakes.NewProwlarr())...)
}

func start(t *testing.T, build func(config.Config) gusset.App, fakes ...any) *harness {
	t.Helper()
	a := gussettest.New(t, build, gussettest.Options[config.Config]{Config: apptest.Configure(t), Fakes: fakes})
	h := &harness{App: &apptest.App{App: a}, t: t}
	h.admin = h.browser()
	return h
}

// browser is a new client that is not signed in. It keeps the session cookie that it gets.
func (h *harness) browser() *gussettest.Client {
	h.t.Helper()
	return h.Visitor().Root()
}

// send reads the answer to a request, which must have this status.
func (h *harness) send[Out any](user *gussettest.Client, status int, method, path string, in any) (out Out) {
	h.t.Helper()
	rec := user.Do(method, path, in)
	if rec.Code != status {
		h.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			h.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return out
}

// signInAsAdmin runs first-run setup, so every later request of the admin's browser has a session. Until setup
// runs, every API route answers 409.
func (h *harness) signInAsAdmin() {
	h.t.Helper()
	h.send[identity.MeResponse](h.admin, http.StatusOK, http.MethodPost, setupAdminPath, identity.CredentialsRequest{Username: testAdminUsername, Password: testAdminPassword})
}

// published are the events of one type that match, oldest first.
func (h *harness) published[E any](match func(E) bool) []E {
	return slices.DeleteFunc(h.Events[E](), func(e E) bool { return !match(e) })
}

// awaitEvent waits for the first event of one type that matches.
func (h *harness) awaitEvent[E any](match func(E) bool) E {
	h.t.Helper()
	var found []E
	h.eventually(fmt.Sprintf("a matching %T", *new(E)), func() bool {
		found = h.published(match)
		return len(found) > 0
	})
	return found[0]
}

// repeat runs every job of one type again, as a crash before the job was marked done would.
func (h *harness) repeat[J any]() {
	h.t.Helper()
	jobs := h.Jobs[J]()
	if len(jobs) == 0 {
		h.t.Fatalf("no %T to repeat", *new(J))
	}
	for _, job := range jobs {
		h.Enqueue(job)
	}
}

// eventually polls check until it holds or the flow had its time.
func (h *harness) eventually(what string, check func() bool) {
	h.t.Helper()
	h.settles(what, func() []string {
		if check() {
			return nil
		}
		return []string{"not yet"}
	})
}

// settles polls an end state's check until it finds no problems, and fails with the last ones it found.
func (h *harness) settles(what string, problems func() []string) {
	h.t.Helper()
	var last []string
	for deadline := time.Now().Add(flowWithin); time.Now().Before(deadline); time.Sleep(pollEvery) {
		h.Settle()
		if last = problems(); len(last) == 0 {
			return
		}
	}
	h.t.Fatalf("%s never settled:\n%s", what, strings.Join(last, "\n"))
}
