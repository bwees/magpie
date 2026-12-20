//go:build jellyfin

package flows_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"magpie/internal/adapters/jellyfin/jellyfintest"
	"magpie/internal/domain"
	"magpie/internal/identity"
	"magpie/internal/platform/settings"
	"magpie/internal/requests"
	requestsapi "magpie/internal/requests/api"

	"go.uber.org/fx"
)

const (
	preferencesPath = "/api/identity/me/preferences"
	myLibraryPath   = requestsPath + "/library/"
	ownerTagPrefix  = "magpie-user-"
	annName         = "ann"
	boName          = "bo"
	userPassword    = "jellyfin password"
)

// ownersFlow is the whole app against a real Jellyfin that sees Magpie's library folders at the same paths.
type ownersFlow struct {
	*requestFlow
	jf              *jellyfintest.Server
	ann, bo         *http.Cookie
	annJF, boJF     string
	annUser, boUser domain.UserID
	store           *settings.Store
}

func newOwnersFlow(t *testing.T) *ownersFlow {
	t.Helper()
	f := &ownersFlow{}
	f.requestFlow = newRequestFlow(t, fx.Populate(&f.store))
	f.jf = jellyfintest.Start(t, filepath.Dir(f.movies))
	f.jf.AddLibrary("Movies", "movies", f.movies)
	conn := settings.JellyfinConnection{URL: f.jf.URL, APIKey: f.jf.APIKey}
	if err := settings.Jellyfin.Set(context.Background(), f.store, conn); err != nil {
		t.Fatal(err)
	}
	f.annJF, f.boJF = f.jf.AddUser(annName, userPassword), f.jf.AddUser(boName, userPassword)
	f.jellyfinAuth.AddUser(identity.JellyfinUser{ID: f.annJF, Name: annName}, userPassword)
	f.jellyfinAuth.AddUser(identity.JellyfinUser{ID: f.boJF, Name: boName}, userPassword)
	f.ann, f.bo = f.signIn(annName, userPassword), f.signIn(boName, userPassword)
	f.annUser, f.boUser = f.me(f.ann), f.me(f.bo)
	return f
}

func (f *ownersFlow) me(session *http.Cookie) domain.UserID {
	f.t.Helper()
	f.session = session
	return getJSON[identity.MeResponse](f.harness, "/api/identity/me").ID
}

// download approves the request when it waits, then runs the movie's release to its import.
func (f *ownersFlow) download(tmdb domain.TmdbID, releaseName string, request requests.RequestResponse) (domain.TitleID, string) {
	f.t.Helper()
	item := release(releaseName, releaseSeeders)
	f.answer(item)
	if request.Status == requestsapi.StatusPending {
		if rec := f.as(f.admin, http.MethodPost, requestsPath+"/"+string(request.ID)+"/approve", requests.ApproveRequestRequest{}); rec.Code != http.StatusOK {
			f.t.Fatalf("approve = %d: %s", rec.Code, rec.Body)
		}
	}
	title := f.titleAdded(tmdb)
	grab := f.startDownload(item, videoOf(item))
	f.completeDownload(item, grab, englishSubbedMovie(), videoOf(item))
	path := f.imported(grab.Download).Path
	// The stack's Jellyfin refresh is a fake, so the test asks the real Jellyfin to scan.
	f.jf.Scan(path)
	return title, path
}

func ownerTag(user domain.UserID) string {
	return ownerTagPrefix + strings.ToLower(string(user))
}

func videosIn(t *testing.T, dir string) []string {
	t.Helper()
	var videos []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == videoExt {
			videos = append(videos, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return videos
}

// Ann and Bo both want Dune and only Bo wants Conclave. Magpie keeps one copy of Dune, tags each Jellyfin item
// with its owners, and Ann's Jellyfin shows only her titles once she asks for that. Each removal keeps the
// file until its last owner goes.
func TestEachUserSeesOnlyTheirTitlesInJellyfinWithOneCopyOnDisk(t *testing.T) {
	f := newOwnersFlow(t)

	dune, dunePath := f.download(duneTmdb, "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.264-GRP", f.request(f.ann, duneTmdb))
	joined := f.request(f.bo, duneTmdb)
	if joined.Status != requestsapi.StatusApproved {
		t.Fatalf("Bo's request for Dune = %s, want approved at once", joined.Status)
	}
	_, conclavePath := f.download(conclaveTmdb, "Conclave.2024.1080p.WEB-DL.DDP5.1.H.264-GRP", f.request(f.bo, conclaveTmdb))

	if videos := videosIn(t, f.movies); len(videos) != 2 {
		t.Errorf("videos on disk = %v, want one copy of each movie", videos)
	}
	f.jf.AwaitTag(dunePath, ownerTag(f.annUser))
	f.jf.AwaitTag(dunePath, ownerTag(f.boUser))
	f.jf.AwaitTag(conclavePath, ownerTag(f.boUser))
	f.session = f.bo
	if got := getJSON[requests.RequestResponse](f.harness, requestsPath+"/"+string(joined.ID)); got.Status != requestsapi.StatusAvailable {
		t.Errorf("Bo's joined request = %s, want AVAILABLE", got.Status)
	}

	if rec := f.as(f.ann, http.MethodPut, preferencesPath, identity.PreferencesRequest{OnlyOwnTitles: true}); rec.Code != http.StatusOK {
		t.Fatalf("only my titles = %d: %s", rec.Code, rec.Body)
	}
	if got := f.jf.Visible(f.annJF); !slices.Equal(got, []string{dunePath}) {
		t.Errorf("Ann sees %v, want only Dune", got)
	}
	if got := f.jf.Visible(f.boJF); len(got) != 2 {
		t.Errorf("Bo sees %v, want both movies", got)
	}

	if rec := f.as(f.bo, http.MethodDelete, myLibraryPath+string(dune), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("Bo removes Dune = %d: %s", rec.Code, rec.Body)
	}
	eventually(t, "Bo's tag gone from Dune", func() bool {
		tags, _ := f.jf.Tags(dunePath)
		return !slices.Contains(tags, ownerTag(f.boUser))
	})
	if _, err := os.Stat(dunePath); err != nil {
		t.Errorf("Dune's file after Bo removed it: %v, want it kept for Ann", err)
	}

	if rec := f.as(f.ann, http.MethodDelete, myLibraryPath+string(dune), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("Ann removes Dune = %d: %s", rec.Code, rec.Body)
	}
	eventually(t, "Dune's file deleted after its last owner removed it", func() bool {
		_, err := os.Stat(dunePath)
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(conclavePath); err != nil {
		t.Errorf("Conclave's file: %v, want it kept", err)
	}
}
