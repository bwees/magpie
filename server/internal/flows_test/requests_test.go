package flows_test

import (
	"net/http"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/identity"
	"magpie/internal/platform/live"
	"magpie/internal/requests"
	requestsapi "magpie/internal/requests/api"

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
	s.jellyfinAuth.AddUser(identity.JellyfinUser{ID: "jf-alice", Name: requesterName}, requesterPassword)
	s.jellyfinAuth.AddUser(identity.JellyfinUser{ID: "jf-bob", Name: otherRequesterName}, otherPassword)
	s.movieOnTMDB(duneTmdb, "Dune: Part Two", movieYear)
	s.movieOnTMDB(conclaveTmdb, "Conclave", movieYear)
	f := &requestFlow{stack: s}
	f.alice, _ = f.signIn(requesterName, requesterPassword)
	f.bob, _ = f.signIn(otherRequesterName, otherPassword)
	return f
}

// openLive opens the live socket of a user, as the web client does.
func openLive(user *gussettest.Client) *gussettest.Live {
	socket := user.Live("/api" + live.Path)
	socket.Emit[gusset.None](live.WatchEvent, live.Watch{})
	return socket
}

func (s *stack) approve(request domain.RequestID) {
	s.t.Helper()
	s.send[requests.RequestResponse](s.admin, http.StatusOK, http.MethodPost, requestsPath+"/"+string(request)+"/approve", requests.ApproveRequestRequest{})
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
		for _, e := range tc.socket.Events[requestsapi.RequestCreated](requestsapi.TypeRequestCreated) {
			got = append(got, e.Request)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s got RequestCreated for %v, want %v", name, got, tc.want)
		}
	}
}

func TestApprovedRequestFollowsCatalogToProcessing(t *testing.T) {
	f := newRequestFlow(t)
	pending := f.request(f.alice, duneTmdb)
	if pending.Status != requestsapi.StatusPending {
		t.Fatalf("status = %s, want PENDING", pending.Status)
	}

	f.approve(pending.ID)
	f.Settle()

	got := f.alice.Get[requests.RequestResponse](requestsPath+"/"+string(pending.ID), nil)
	if got.Status != requestsapi.StatusProcessing || got.TitleID == nil || got.TotalItems != 1 {
		t.Errorf("request = %+v, want PROCESSING with its Title linked", got)
	}
}
