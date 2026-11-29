package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// byDatePlayed keys a user's videos sorted by play date, newest first and undated last, as Jellyfin sorts.
const byDatePlayed = "byDatePlayed"

// playbackServer answers /Users and /Items as Jellyfin 12 does, for the items each user and listing hold.
type playbackServer struct {
	t     *testing.T
	items map[string]map[string][]videoItem // user → filter or byDatePlayed → items

	mu       sync.Mutex
	requests map[string]int // listing → pages asked for
}

func listingOf(q url.Values) string {
	if q.Get(paramSortBy) == sortDatePlayed && q.Get(paramSortOrder) == sortDescending && q.Get(paramFilters) == "" {
		return byDatePlayed
	}
	return q.Get(paramFilters)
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
		listing := listingOf(q)
		p.mu.Lock()
		p.requests[listing]++
		p.mu.Unlock()
		all := p.items[q.Get(paramUserID)][listing]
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

func startPlayback(t *testing.T, items map[string]map[string][]videoItem) (*Library, *playbackServer) {
	t.Helper()
	p := &playbackServer{t: t, items: items, requests: map[string]int{}}
	server := httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(server.Close)
	return newLibrary(t, server.URL), p
}

func TestPlayHistoryListsEachUsersFinishedAndStartedVideosOnce(t *testing.T) {
	finished := videoItem{ID: "movie", Path: recordedMoviePath, UserData: userData{Played: true, PlayCount: 2, LastPlayedDate: &lastPlayed}}
	// startedEarly stopped before the resume threshold: dated, but neither played nor resumable.
	startedEarly := videoItem{ID: "episode", Path: resumingPath, UserData: userData{PlayCount: 1, LastPlayedDate: &lastPlayed}}
	unplayed := videoItem{ID: "unplayed", Path: "/movies/unplayed.mkv"}
	folder := videoItem{ID: "no-path", UserData: userData{Played: true}}
	l, _ := startPlayback(t, map[string]map[string][]videoItem{
		userA: {filterPlayed: {finished, folder}, byDatePlayed: {startedEarly, finished, unplayed}},
		userB: {filterPlayed: {finished}, byDatePlayed: {finished, unplayed}},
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
		{Path: resumingPath, User: userA, PlayCount: 1, LastPlayedAt: &lastPlayed},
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
	l, _ := startPlayback(t, map[string]map[string][]videoItem{userA: {filterPlayed: items}})

	got, err := l.PlayHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != manyItems {
		t.Errorf("PlayHistory has %d records, want %d", len(got), manyItems)
	}
}

func TestPlayHistoryStopsListingAtTheFirstUndatedVideo(t *testing.T) {
	items := []videoItem{{ID: "recent", Path: "/movies/recent.mkv", UserData: userData{LastPlayedDate: &lastPlayed}}}
	for i := range manyItems {
		items = append(items, videoItem{ID: strconv.Itoa(i), Path: fmt.Sprintf("/movies/%d.mkv", i)})
	}
	l, server := startPlayback(t, map[string]map[string][]videoItem{userA: {byDatePlayed: items}})

	got, err := l.PlayHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "/movies/recent.mkv" {
		t.Errorf("PlayHistory = %+v, want only the dated video", got)
	}
	if pages := server.requests[byDatePlayed]; pages != len([]string{userA, userB}) {
		t.Errorf("asked for %d pages by play date, want one per user", pages)
	}
}

func TestPlayHistoryWithoutAConnectionSaysJellyfinIsUnavailable(t *testing.T) {
	_, err := newLibrary(t, "").PlayHistory(context.Background())
	if !errors.Is(err, library.ErrJellyfinUnavailable) {
		t.Errorf("err = %v, want ErrJellyfinUnavailable", err)
	}
}
