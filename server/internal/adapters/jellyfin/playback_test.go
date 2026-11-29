package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"magpie/internal/library"
)

const (
	userA        = "user-a"
	userB        = "user-b"
	resumingPath = "/data/media/tv/Show (2020)/Season 01/Show S01E01.mkv"
	// manyItems spans two pages.
	manyItems = playHistoryPageSize + 1
)

var lastPlayed = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

// playbackServer answers /Users and /Items as Jellyfin 12 does, for the items each user and filter hold.
type playbackServer struct {
	t     *testing.T
	items map[string]map[string][]videoItem // user → filter → items
}

func (p *playbackServer) serve(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get(authorizationHeader) != fmt.Sprintf(tokenAuthorization, testAPIKey) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch req.URL.Path {
	case pathUsers:
		writeJSON(p.t, w, []jellyfinUser{{ID: userA}, {ID: userB}})
	case pathItems:
		q := req.URL.Query()
		if q.Get(paramItemTypes) != videoItemTypes || q.Get(paramFields) != fieldPath || q.Get(paramRecursive) != queryTrue {
			p.t.Errorf("GET %s, want recursive movies and episodes with their path", req.URL)
		}
		all := p.items[q.Get(paramUserID)][q.Get(paramFilters)]
		start, _ := strconv.Atoi(q.Get(paramStartIndex))
		limit, _ := strconv.Atoi(q.Get(paramLimit))
		end := min(start+limit, len(all))
		writeJSON(p.t, w, itemsPage{Items: all[min(start, end):end], TotalRecordCount: len(all)})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func startPlayback(t *testing.T, items map[string]map[string][]videoItem) *Library {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc((&playbackServer{t: t, items: items}).serve))
	t.Cleanup(server.Close)
	return newLibrary(t, server.URL)
}

func TestPlayHistoryListsEachUsersFinishedAndStartedVideosOnce(t *testing.T) {
	finished := videoItem{ID: "movie", Path: recordedMoviePath, UserData: userData{Played: true, PlayCount: 2, LastPlayedDate: &lastPlayed}}
	resuming := videoItem{ID: "episode", Path: resumingPath, UserData: userData{LastPlayedDate: &lastPlayed}}
	folder := videoItem{ID: "no-path", UserData: userData{Played: true}}
	l := startPlayback(t, map[string]map[string][]videoItem{
		userA: {filterPlayed: {finished, folder}, filterResumable: {resuming}},
		userB: {filterPlayed: {finished}, filterResumable: {finished}},
	})

	got, err := l.PlayHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b library.PlayRecord) int {
		return strings.Compare(a.User+a.Path, b.User+b.Path)
	})
	want := []library.PlayRecord{
		{Path: recordedMoviePath, User: userA, Played: true, PlayCount: 2, LastPlayedAt: &lastPlayed},
		{Path: resumingPath, User: userA, LastPlayedAt: &lastPlayed},
		{Path: recordedMoviePath, User: userB, Played: true, PlayCount: 2, LastPlayedAt: &lastPlayed},
	}
	if len(got) != len(want) {
		t.Fatalf("PlayHistory = %+v, want %+v", got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Path != w.Path || g.User != w.User || g.Played != w.Played || g.PlayCount != w.PlayCount || !g.LastPlayedAt.Equal(*w.LastPlayedAt) {
			t.Errorf("record %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestPlayHistoryReadsEveryPage(t *testing.T) {
	items := make([]videoItem, 0, manyItems)
	for i := range manyItems {
		items = append(items, videoItem{ID: strconv.Itoa(i), Path: fmt.Sprintf("/movies/%d.mkv", i), UserData: userData{Played: true}})
	}
	l := startPlayback(t, map[string]map[string][]videoItem{userA: {filterPlayed: items}})

	got, err := l.PlayHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != manyItems {
		t.Errorf("PlayHistory has %d records, want %d", len(got), manyItems)
	}
}

func TestPlayHistoryWithoutAConnectionSaysJellyfinIsUnavailable(t *testing.T) {
	_, err := newLibrary(t, "").PlayHistory(context.Background())
	if !errors.Is(err, library.ErrJellyfinUnavailable) {
		t.Errorf("err = %v, want ErrJellyfinUnavailable", err)
	}
}
