package flows_test

import (
	"net/http"
	"slices"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const (
	otherRequesterName = "bob"
	otherPassword      = "bob jellyfin password"
	duneTmdb           = domain.TmdbID(693134)
	conclaveTmdb       = domain.TmdbID(974576)
	movieYear          = 2024
)

// requestFlow is the stack with two Jellyfin requesters and a TMDB that knows two movies.
type requestFlow struct {
	*stack
	alice, bob *gussettest.Client
}

func newRequestFlow(t *testing.T, fakes ...any) *requestFlow {
	t.Helper()
	s := newStack(t, fakes...)
	s.jellyfinAuth.AddUser(clients.JellyfinUser{ID: "jf-alice", Name: requesterName}, requesterPassword)
	s.jellyfinAuth.AddUser(clients.JellyfinUser{ID: "jf-bob", Name: otherRequesterName}, otherPassword)
	s.movieOnTMDB(duneTmdb, "Dune: Part Two", movieYear)
	s.movieOnTMDB(conclaveTmdb, "Conclave", movieYear)
	f := &requestFlow{stack: s}
	f.alice, _ = f.signIn(requesterName, requesterPassword)
	f.bob, _ = f.signIn(otherRequesterName, otherPassword)
	return f
}

// openLive opens the live socket of a user, as the web client does.
func openLive(user *gussettest.Client) *gussettest.Live {
	socket := user.Live("/api" + controllers.Path)
	socket.Emit[gusset.None](controllers.WatchEvent, dtos.Watch{})
	return socket
}

func (s *stack) approve(request domain.RequestID) {
	s.t.Helper()
	s.send[dtos.RequestResponse](s.admin, http.StatusOK, http.MethodPost, requestsPath+"/"+string(request)+"/approve", dtos.ApproveRequestRequest{})
}

func TestRequesterSocketGetsOnlyTheirOwnRequestEvents(t *testing.T) {
	f := newRequestFlow(t)
	aliceSocket, adminSocket := openLive(f.alice), openLive(f.admin)

	bobs := f.request(f.bob, duneTmdb)
	alices := f.request(f.alice, conclaveTmdb)
	f.Settle()

	for name, tc := range map[string]struct {
		socket *gussettest.Live
		want   []domain.RequestID
	}{"admin": {adminSocket, []domain.RequestID{bobs.ID, alices.ID}}, "alice": {aliceSocket, []domain.RequestID{alices.ID}}} {
		var got []domain.RequestID
		for _, e := range tc.socket.Events[events.RequestCreated](events.TypeRequestCreated) {
			got = append(got, e.Request)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s got RequestCreated for %v, want %v", name, got, tc.want)
		}
	}
}

// Catalog fetches the Title for the first request, and already has it for the second one.
func TestApprovedRequestsFollowCatalogToProcessing(t *testing.T) {
	f := newRequestFlow(t)
	pending := []dtos.RequestResponse{f.request(f.alice, duneTmdb), f.request(f.bob, duneTmdb)}

	for _, request := range pending {
		if request.Status != domain.StatusPending {
			t.Fatalf("status = %s, want PENDING", request.Status)
		}
		f.approve(request.ID)
		f.Settle()

		got := f.admin.Get[dtos.RequestResponse](requestsPath+"/"+string(request.ID), nil)
		if got.Status != domain.StatusProcessing || got.TitleID == nil || got.TotalItems != 1 {
			t.Errorf("request = %+v, want PROCESSING with its Title linked", got)
		}
	}
}
