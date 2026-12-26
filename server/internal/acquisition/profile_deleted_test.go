package acquisition_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"magpie/internal/acquisition"
	"magpie/internal/acquisition/api"
	"magpie/internal/domain"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/parse"
)

func (f searchFixture) defaultProfile(t *testing.T) domain.ProfileID {
	t.Helper()
	id, err := acquisition.DefaultProfileKey.Get(context.Background(), f.store)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// onMissingProfile points the title at a profile that doesn't exist, as an older release could leave it.
func (f searchFixture) onMissingProfile() {
	f.title.Profile = domain.NewID[domain.ProfileID]()
	f.catalog.PutTitle(f.title)
}

// Seed acquisition #52.
func TestDeletingAProfilePublishesProfileDeletedNamingTheDefault(t *testing.T) {
	f := newSearchFixture(t)
	uhd := f.presetProfile(t, api.Preset2160p)

	if err := f.quality.DeleteProfile(context.Background(), uhd); err != nil {
		t.Fatal(err)
	}

	deleted := waitFor[api.ProfileDeleted](t, f, 1)[0]
	if want := (api.ProfileDeleted{Profile: uhd, ReplacedBy: f.defaultProfile(t)}); deleted != want {
		t.Errorf("ProfileDeleted = %+v, want %+v", deleted, want)
	}
}

func TestDeletingTheDefaultProfilePublishesNothing(t *testing.T) {
	f := newSearchFixture(t)

	if err := f.quality.DeleteProfile(context.Background(), f.defaultProfile(t)); err == nil {
		t.Fatal("deleted the default profile")
	}
	if got := f.app.Events[api.ProfileDeleted](); len(got) != 0 {
		t.Errorf("ProfileDeleted = %+v, want none", got)
	}
}

func TestASearchForATitleOnAMissingProfileUsesTheDefault(t *testing.T) {
	f := newSearchFixture(t)
	f.onMissingProfile()
	f.indexer(t, fastID, "Fast", idCaps, fastAnswer, release(acceptedName))

	started := f.start(t)

	if started.Profile.ID != f.defaultProfile(t) {
		t.Errorf("search profile = %s, want the default %s", started.Profile.ID, f.defaultProfile(t))
	}
	if done := f.completed(t); done.Accepted != 1 {
		t.Errorf("SearchCompleted = %+v, want the 1080p release accepted", done)
	}
}

func TestRSSForATitleOnAMissingProfileUsesTheDefault(t *testing.T) {
	f := newSearchFixture(t)
	f.onMissingProfile()
	f.indexer(t, fastID, "Fast", idCaps, 0)
	f.prowlarr.SetRSS(fastID, published(acceptedName, time.Hour, f.app.Now()))

	f.readFeed(t)

	if grabs := f.grabbed(); len(grabs) != 1 || grabs[0].Release != acceptedName {
		t.Errorf("grabs = %+v, want %s grabbed under the default profile", grabs, acceptedName)
	}
}

func TestAFileOfATitleOnAMissingProfileIsScoredUnderTheDefault(t *testing.T) {
	f := newSearchFixture(t)
	f.onMissingProfile()

	f.app.Deliver(t, f.fileImported(bluray1080p, parse.QualityBluray1080p, domain.OriginDownload))

	if met := f.cutoffMet(); len(met) != 1 {
		t.Errorf("CutoffMet = %+v, want the file at the 1080p default's cutoff", met)
	}
}

func TestSearchingATitleWithNoProfileLeftIsAProfileNotFound(t *testing.T) {
	f := newSearchFixture(t)
	f.onMissingProfile()
	if err := acquisition.DefaultProfileKey.Set(context.Background(), f.store, domain.NewID[domain.ProfileID]()); err != nil {
		t.Fatal(err)
	}

	rec := do(serve(f.app, admin()), http.MethodPost, "/api/acquisition/searches", startBody(f.title.ID))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("start = %d %s, want 404", rec.Code, rec.Body)
	}
	if got := apptest.Problem(t, rec); got.Code != acquisition.ErrProfileNotFound.Code || got.Detail == "" {
		t.Errorf("problem = %+v, want a profile-not-found with a detail", got)
	}
}
