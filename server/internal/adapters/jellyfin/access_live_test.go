//go:build jellyfin

package jellyfin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"magpie/internal/adapters/jellyfin/jellyfintest"
	"magpie/internal/domain"
	"magpie/internal/platform/settings"
	"magpie/internal/requests"
)

const (
	duneTmdb      = domain.TmdbID(438631)
	conclaveTmdb  = domain.TmdbID(974576)
	severanceTmdb = domain.TmdbID(95396)
	userPassword  = "user-password"
)

// liveLibrary is a real Jellyfin with two movies and a one-episode series, and two users who see everything.
type liveLibrary struct {
	jf                                 *jellyfintest.Server
	access                             *Access
	movies                             string
	dune, conclave, severance, episode string
	alice, bob                         string
}

func newLiveLibrary(t *testing.T) *liveLibrary {
	t.Helper()
	media := t.TempDir()
	movies, tv := filepath.Join(media, "movies"), filepath.Join(media, "tv")
	l := &liveLibrary{
		movies:    movies,
		dune:      writeVideo(t, filepath.Join(movies, "Dune (2021) [tmdbid-438631]", "Dune (2021).mkv")),
		conclave:  writeVideo(t, filepath.Join(movies, "Conclave (2024) [tmdbid-974576]", "Conclave (2024).mkv")),
		severance: filepath.Join(tv, "Severance (2022) [tmdbid-95396]"),
	}
	l.episode = writeVideo(t, filepath.Join(l.severance, "Season 01", "Severance S01E01.mkv"))
	l.jf = jellyfintest.Start(t, media)
	l.jf.AddLibrary("Movies", "movies", movies)
	l.jf.AddLibrary("Shows", "tvshows", tv)
	l.jf.Scan(l.dune, l.conclave, l.severance)
	l.alice, l.bob = l.jf.AddUser("alice", userPassword), l.jf.AddUser("bob", userPassword)
	l.access = NewAccess(newStore(t, settings.JellyfinConnection{URL: l.jf.URL, APIKey: l.jf.APIKey}))
	return l
}

func writeVideo(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertPaths(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestOwnTitlesFilterShowsOnlyTheTaggedTitlesOnJellyfin(t *testing.T) {
	ctx := context.Background()
	l := newLiveLibrary(t)
	alice, bob := domain.NewID[domain.UserID](), domain.NewID[domain.UserID]()

	err := l.access.TagLibrary(ctx, []requests.TitleTags{
		{Kind: domain.MediaKindMovie, Tmdb: duneTmdb, Owners: []domain.UserID{alice, bob}},
		{Kind: domain.MediaKindMovie, Tmdb: conclaveTmdb, Owners: []domain.UserID{bob}},
		{Kind: domain.MediaKindSeries, Tmdb: severanceTmdb, Owners: []domain.UserID{alice}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, true} {
		if err := l.access.ShowOnlyOwnTitles(ctx, l.alice, alice, on); err != nil {
			t.Fatal(err)
		}
	}

	if got := l.jf.AllowedTags(l.alice); !slices.Equal(got, []string{ownerTag(alice)}) {
		t.Errorf("alice's allowed tags = %v, want her tag once", got)
	}
	assertPaths(t, "alice sees", l.jf.Visible(l.alice), l.dune, l.severance, l.episode)
	assertPaths(t, "alice's latest", l.jf.Latest(l.alice), l.dune, l.episode)
	assertPaths(t, "bob sees", l.jf.Visible(l.bob), l.dune, l.conclave, l.severance, l.episode)

	if err := l.access.TagTitle(ctx, requests.TitleTags{Kind: domain.MediaKindMovie, Tmdb: conclaveTmdb, Owners: []domain.UserID{bob, alice}, Paths: []string{l.conclave}}); err != nil {
		t.Fatal(err)
	}
	if err := l.access.TagTitle(ctx, requests.TitleTags{Kind: domain.MediaKindSeries, Tmdb: severanceTmdb}); err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "alice sees after joining Conclave and leaving Severance", l.jf.Visible(l.alice), l.dune, l.conclave)

	if err := l.access.ShowOnlyOwnTitles(ctx, l.alice, alice, false); err != nil {
		t.Fatal(err)
	}
	if got := l.jf.AllowedTags(l.alice); len(got) != 0 {
		t.Errorf("alice's allowed tags = %v, want none", got)
	}
	assertPaths(t, "alice sees with the filter off", l.jf.Visible(l.alice), l.dune, l.conclave, l.severance, l.episode)
}

func TestTagsSurviveAFullMetadataRefresh(t *testing.T) {
	ctx := context.Background()
	l := newLiveLibrary(t)
	alice := domain.NewID[domain.UserID]()

	if err := l.access.TagTitle(ctx, requests.TitleTags{Kind: domain.MediaKindMovie, Tmdb: duneTmdb, Owners: []domain.UserID{alice}, Paths: []string{l.dune}}); err != nil {
		t.Fatal(err)
	}
	l.jf.ReplaceAllMetadata(l.dune)
	l.jf.AwaitTag(l.dune, ownerTag(alice))

}

func TestANewFileGetsItsTagsBeforeJellyfinScansIt(t *testing.T) {
	ctx := context.Background()
	l := newLiveLibrary(t)
	alice := domain.NewID[domain.UserID]()
	matrix := writeVideo(t, filepath.Join(l.movies, "The Matrix (1999) [tmdbid-603]", "The Matrix (1999).mkv"))
	tags := requests.TitleTags{Kind: domain.MediaKindMovie, Tmdb: 603, Owners: []domain.UserID{alice}, Paths: []string{matrix}}

	if err := l.access.TagTitle(ctx, tags); !errors.Is(err, requests.ErrNotInJellyfin) {
		t.Fatalf("TagTitle before the scan = %v, want ErrNotInJellyfin", err)
	}
	l.jf.Scan(matrix)
	if err := l.access.TagTitle(ctx, tags); err != nil {
		t.Fatal(err)
	}

	l.jf.AwaitTag(matrix, ownerTag(alice))
	l.jf.ReplaceAllMetadata(matrix)
	l.jf.AwaitTag(matrix, ownerTag(alice))
	if err := l.access.ShowOnlyOwnTitles(ctx, l.alice, alice, true); err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "alice sees", l.jf.Visible(l.alice), matrix)
}

func TestTagTitleWaitsForAMovieFileJellyfinHasNotFound(t *testing.T) {
	l := newLiveLibrary(t)
	renamed := filepath.Join(filepath.Dir(l.dune), "Dune (2021) - 2160p.mkv")

	err := l.access.TagTitle(context.Background(), requests.TitleTags{Kind: domain.MediaKindMovie, Tmdb: duneTmdb, Paths: []string{renamed}})

	if !errors.Is(err, requests.ErrNotInJellyfin) {
		t.Errorf("TagTitle = %v, want ErrNotInJellyfin", err)
	}
	if err := l.access.TagTitle(context.Background(), requests.TitleTags{Kind: domain.MediaKindSeries, Tmdb: domain.TmdbID(1)}); !errors.Is(err, requests.ErrNotInJellyfin) {
		t.Errorf("TagTitle for an unknown series = %v, want ErrNotInJellyfin", err)
	}
}
