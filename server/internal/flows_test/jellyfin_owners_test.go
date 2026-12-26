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

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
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
	ann, bo         *gussettest.Client
	annJF, boJF     string
	annUser, boUser domain.UserID
	store           *settings.Store
}

func newOwnersFlow(t *testing.T) *ownersFlow {
	t.Helper()
	f := &ownersFlow{}
	f.requestFlow = newRequestFlow(t)
	f.store = f.Get[*settings.Store]()
	f.jf = jellyfintest.Start(t, filepath.Dir(f.movies))
	f.jf.AddLibrary("Movies", "movies", f.movies)
	conn := settings.JellyfinConnection{URL: f.jf.URL, APIKey: f.jf.APIKey}
	if err := settings.Jellyfin.Set(context.Background(), f.store, conn); err != nil {
		t.Fatal(err)
	}
	f.annJF, f.boJF = f.jf.AddUser(annName, userPassword), f.jf.AddUser(boName, userPassword)
	f.jellyfinAuth.AddUser(identity.JellyfinUser{ID: f.annJF, Name: annName}, userPassword)
	f.jellyfinAuth.AddUser(identity.JellyfinUser{ID: f.boJF, Name: boName}, userPassword)
	var ann, bo identity.MeResponse
	f.ann, ann = f.signIn(annName, userPassword)
	f.bo, bo = f.signIn(boName, userPassword)
	f.annUser, f.boUser = ann.ID, bo.ID
	return f
}

// download approves the request when it waits, then runs the movie's release to its import.
func (f *ownersFlow) download(tmdb domain.TmdbID, releaseName string, request requests.RequestResponse) (domain.TitleID, string) {
	f.t.Helper()
	item := f.release(releaseName, releaseSeeders)
	f.answer(item)
	if request.Status == requestsapi.StatusPending {
		f.approve(request.ID)
	}
	title := f.titleAdded(tmdb)
	path := f.stack.download(item, englishSubbedMovie()).Path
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
	if got := f.bo.Get[requests.RequestResponse](requestsPath+"/"+string(joined.ID), nil); got.Status != requestsapi.StatusAvailable {
		t.Errorf("Bo's joined request = %s, want AVAILABLE", got.Status)
	}

	f.send[gusset.None](f.ann, http.StatusOK, http.MethodPut, preferencesPath, identity.PreferencesRequest{OnlyOwnTitles: true})
	if got := f.jf.Visible(f.annJF); !slices.Equal(got, []string{dunePath}) {
		t.Errorf("Ann sees %v, want only Dune", got)
	}
	if got := f.jf.Visible(f.boJF); len(got) != 2 {
		t.Errorf("Bo sees %v, want both movies", got)
	}

	f.send[gusset.None](f.bo, http.StatusNoContent, http.MethodDelete, myLibraryPath+string(dune), nil)
	f.eventually("Bo's tag gone from Dune", func() bool {
		tags, _ := f.jf.Tags(dunePath)
		return !slices.Contains(tags, ownerTag(f.boUser))
	})
	if _, err := os.Stat(dunePath); err != nil {
		t.Errorf("Dune's file after Bo removed it: %v, want it kept for Ann", err)
	}

	f.send[gusset.None](f.ann, http.StatusNoContent, http.MethodDelete, myLibraryPath+string(dune), nil)
	f.eventually("Dune's file deleted after its last owner removed it", func() bool {
		_, err := os.Stat(dunePath)
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(conclavePath); err != nil {
		t.Errorf("Conclave's file: %v, want it kept", err)
	}
}
