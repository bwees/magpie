package acquisition_test

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"
)

// useTieredProfile gives the title a profile with WEB 2160p as the cutoff above a WEB 1080p group. Only
// the HIGH group scores, so the profile's maximum attainable CF score is tierHighScore.
func (f searchFixture) useTieredProfile(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	high, err := f.quality.CreateFormat(ctx, decision.CustomFormat{
		Name: "Tier High", Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: `^HIGH$`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := f.quality.CreateProfile(ctx, domain.Profile{
		Name: "Tiered", UpgradeAllowed: true, PropersMode: domain.PropersPreferAndUpgrade,
		Items: []domain.ProfileItem{
			{Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL2160p)}, Allowed: true},
			{
				Group:     &domain.QualityGroup{ID: tieredGroupID, Name: "WEB 1080p"},
				Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL1080p), profileQuality(parse.QualityWEBRip1080p)},
				Allowed:   true,
			},
		},
		FormatScores: []domain.FormatScore{{Format: high.ID, Name: high.Name, Score: tierHighScore}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.title.Profile = profile.ID
	f.catalog.PutTitle(f.title)
}

func (f searchFixture) setSettleWindow(t *testing.T, window time.Duration) {
	t.Helper()
	if err := repositories.SettleWindowKey.Set(context.Background(), f.store, settings.Duration(window)); err != nil {
		t.Fatal(err)
	}
}

func (f searchFixture) setDelay(t *testing.T, delay time.Duration) {
	t.Helper()
	if err := repositories.DefaultDelayKey.Set(context.Background(), f.store, settings.Duration(delay)); err != nil {
		t.Fatal(err)
	}
}

func (f searchFixture) startAuto(t *testing.T, trigger domain.SearchTrigger) providers.SearchSnapshot {
	t.Helper()
	s, err := f.searches.Start(context.Background(), domain.SearchRequest{Title: f.title.ID, Trigger: trigger})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// settle waits until every automatic grab ran, also the ones of the searches that a grab queued.
func (f searchFixture) settle(t *testing.T) {
	t.Helper()
	until(t, "an automatic grab", func() bool {
		started, grabs := f.app.Events[events.SearchStarted](), f.app.Jobs[services.SettleSearch]()
		waits := func(e events.SearchStarted) bool {
			return !e.Interactive && !slices.Contains(grabs, services.SettleSearch{Search: e.Search})
		}
		f.app.Settle()
		return !slices.ContainsFunc(started, waits) && len(f.app.Events[events.SearchStarted]()) == len(started)
	})
}

func (f searchFixture) grabbed() []events.ReleaseGrabbed {
	return f.app.Events[events.ReleaseGrabbed]()
}

// searchTasks are the searches that were queued to run in the background.
func (f searchFixture) searchTasks() []domain.SearchRequest {
	return f.app.Jobs[domain.SearchRequest]()
}

func (f searchFixture) pending(t *testing.T) []domain.PendingRelease {
	t.Helper()
	list, err := f.repo.PendingReleases(context.Background(), f.title.ID)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (f searchFixture) readFeed(t *testing.T) {
	t.Helper()
	f.app.Enqueue(services.ReadFeed{Indexer: fastID})
	f.settle(t)
}

func (f searchFixture) addTitle(t *testing.T, origin domain.Origin) events.TitleAdded {
	t.Helper()
	f.title.Origin = origin
	f.catalog.PutTitle(f.title)
	return events.TitleAdded{Title: f.title.ID, Kind: f.title.Kind, Released: f.title.Released, Origin: origin}
}

// assertSpread checks that the n searches queued now start one after the other, MinSweepGap apart.
func (f searchFixture) assertSpread(t *testing.T, n int) {
	t.Helper()
	f.app.Settle()
	started := func() int { return len(f.app.Events[events.SearchStarted]()) }
	before := started() - 1 // the first one doesn't wait
	for i := 1; i < n; i++ {
		f.app.Advance(domain.MinSweepGap - time.Second)
		if got := started() - before; got != i {
			t.Errorf("%d searches started less than %s after search %d", got-i, domain.MinSweepGap, i)
		}
		f.app.Advance(time.Second)
		if got := started() - before; got != i+1 {
			t.Errorf("%d searches started after %d gaps, want %d", got, i, i+1)
		}
	}
}

// useScoredProfile gives the title a profile ordering WEB 2160p above WEB 1080p with upgrade-until 2000.
// Releases from HIGH score 2300 and from LOW 1700.
func (f searchFixture) useScoredProfile(t *testing.T, cutoff int) domain.Profile {
	t.Helper()
	ctx := context.Background()
	var scores []domain.FormatScore
	for name, score := range map[string]int{"HIGH": highTierScore, "LOW": lowTierScore} {
		format, err := f.quality.CreateFormat(ctx, decision.CustomFormat{
			Name: "Tier " + name, Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: "^" + name + "$"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		scores = append(scores, domain.FormatScore{Format: format.ID, Name: format.Name, Score: score})
	}
	profile, err := f.quality.CreateProfile(ctx, domain.Profile{
		Name: "Scored", UpgradeAllowed: true, PropersMode: domain.PropersPreferAndUpgrade,
		Items: []domain.ProfileItem{
			{Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL2160p)}, Allowed: true},
			{Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL1080p)}, Allowed: true},
		},
		Cutoff: cutoff, CutoffFormatScore: upgradeUntil, MinUpgradeFormatScore: 1, FormatScores: scores,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.title.Profile = profile.ID
	f.catalog.PutTitle(f.title)
	return profile
}

func (f searchFixture) presetProfile(t *testing.T, preset domain.QualityPreset) domain.ProfileID {
	t.Helper()
	profiles, err := f.quality.Profiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		if p.Preset == preset {
			return p.ID
		}
	}
	t.Fatalf("no %s preset", preset)
	return ""
}

func (f searchFixture) fileImported(name string, id parse.QualityID, origin domain.Origin) events.FileImported {
	return events.FileImported{
		MediaFile: domain.NewID[domain.MediaFileID](), Title: f.title.ID, Path: "/movies/Movie Title (2024)/Movie Title (2024).mkv",
		Quality: profileQuality(id), ReleaseName: name, Size: fileSize, Origin: origin, Episodes: []domain.EpisodeRef{},
	}
}

func (f searchFixture) cutoffMet() []events.CutoffMet { return f.app.Events[events.CutoffMet]() }

func (f searchFixture) cutoffStatus(t *testing.T, file domain.MediaFileID) (domain.CutoffStatus, error) {
	t.Helper()
	score, err := f.repo.FileScore(t.Context(), file)
	if err != nil {
		return domain.CutoffStatus{}, err
	}
	statuses, err := f.repo.CutoffStatuses(t.Context(), score.Title)
	at := slices.IndexFunc(statuses, func(s domain.CutoffStatus) bool { return s.File == file })
	return statuses[at], err
}

func (f searchFixture) sweptTitles(t *testing.T) []domain.TitleID {
	t.Helper()
	if err := f.searches.SweepCutoffUnmet(context.Background()); err != nil {
		t.Fatal(err)
	}
	var titles []domain.TitleID
	for _, req := range f.searchTasks() {
		titles = append(titles, req.Title)
	}
	return titles
}

// torrentRelease is a release offered as a .torrent through Prowlarr.
func (f searchFixture) torrentRelease(name string, files ...string) domain.TorznabItem {
	item := release(name)
	item.MagnetURI = ""
	item.DownloadURL = downloadLink + name
	f.prowlarr.SetDownload(item.DownloadURL, clients.TorrentPayload{Torrent: torrentFile(name, files...)})
	return item
}

// searched runs an interactive search over one indexer offering items and waits for it to finish.
func (f searchFixture) searched(t *testing.T, items ...domain.TorznabItem) providers.SearchSnapshot {
	t.Helper()
	f.indexer(t, fastID, "Fast", idCaps, 0, items...)
	return f.finished(t, f.start(t).ID)
}

func (f searchFixture) grab(t *testing.T, s providers.SearchSnapshot, name string) services.GrabResult {
	t.Helper()
	result, err := f.downloads.Grab(context.Background(), s.ID, releaseNamed(t, s, name), false)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// poll runs one qBittorrent poll and the check jobs it queued.
func (f searchFixture) poll(t *testing.T) {
	t.Helper()
	if err := f.downloads.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.app.Settle()
}

func (f searchFixture) blocklist(t *testing.T) []domain.BlocklistEntry {
	t.Helper()
	entries, err := f.repo.Blocklist(context.Background(), f.title.ID)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f searchFixture) download(t *testing.T, id domain.DownloadID) domain.Download {
	t.Helper()
	list, err := f.repo.DownloadsForTitle(context.Background(), f.title.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range list {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("no download %s", id)
	return domain.Download{}
}

func (f searchFixture) setOptions(t *testing.T, change func(*services.DownloadOptions)) {
	t.Helper()
	ctx := context.Background()
	o, err := f.downloads.Options(ctx)
	if err != nil {
		t.Fatal(err)
	}
	change(&o)
	if _, err := f.downloads.SetOptions(ctx, o); err != nil {
		t.Fatal(err)
	}
}

// assertRejected checks the one ReleaseRejected: dropped is the rejected download and next its fallback, each
// nil when there is none.
func (f searchFixture) assertRejected(t *testing.T, reason domain.RejectionReason, dropped, next *domain.DownloadID) events.ReleaseRejected {
	t.Helper()
	rejected := waitFor[events.ReleaseRejected](t, f, 1)[0]
	if rejected.Reason != reason || rejected.Title != f.title.ID {
		t.Errorf("ReleaseRejected = %+v, want %s", rejected, reason)
	}
	if !sameDownload(rejected.Download, dropped) {
		t.Errorf("ReleaseRejected.Download = %v, want %v", rejected.Download, dropped)
	}
	if !sameDownload(rejected.Next, next) {
		t.Errorf("ReleaseRejected.Next = %v, want %v", rejected.Next, next)
	}
	return rejected
}

func (f searchFixture) assertBlocklisted(t *testing.T, reason domain.BlocklistReason, expires *time.Time) domain.BlocklistEntry {
	t.Helper()
	entries := f.blocklist(t)
	if len(entries) != 1 || entries[0].Reason != reason {
		t.Fatalf("blocklist = %+v, want one %s entry", entries, reason)
	}
	got := entries[0].ExpiresAt
	if (expires == nil) != (got == nil) || (expires != nil && !got.Equal(*expires)) {
		t.Errorf("%s entry expires %v, want %v", reason, got, expires)
	}
	return entries[0]
}

// startedMagnet grabs a release as a magnet and lets it pass its metadata check.
func (f searchFixture) startedMagnet(t *testing.T, s providers.SearchSnapshot, name string, files ...clients.TorrentFile) domain.DownloadID {
	t.Helper()
	result := f.grab(t, s, name)
	f.qbit.SetFiles(magnetHash(name), files...)
	f.poll(t)
	if !f.qbit.Running(magnetHash(name)) {
		t.Fatalf("%s didn't pass its check", name)
	}
	return *result.Download
}

func (f searchFixture) defaultProfile(t *testing.T) domain.ProfileID {
	t.Helper()
	id, err := repositories.DefaultProfileKey.Get(context.Background(), f.store)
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

func (f searchFixture) libraryFile(name string, transcoded bool, hash string) domain.MediaFile {
	file := domain.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: f.title.ID, Episodes: []domain.EpisodeRef{},
		RootFolder: "/movies", Path: "/movies/Movie Title (2024)/Movie Title (2024).mkv", Quality: profileQuality(parse.QualityWEBDL1080p),
		ReleaseName: name, InfoHash: hash, Transcoded: transcoded, Origin: domain.OriginDownload,
	}
	f.library.Put(file, "")
	return file
}

func (f searchFixture) regrab(t *testing.T) {
	t.Helper()
	f.regrabIssue(t, domain.NewID[domain.IssueID]())
}

// regrabIssue publishes the issue's REGRAB.
func (f searchFixture) regrabIssue(t *testing.T, issue domain.IssueID, removed ...domain.DownloadID) {
	t.Helper()
	action := events.IssueActionRequested{Issue: issue, Title: f.title.ID, Action: events.IssueActionRegrab, RemovedDownloads: removed}
	f.app.Deliver(t, action)
}

// regrabbed waits for the one REGRAB search and returns it.
func (f searchFixture) regrabbed(t *testing.T) providers.SearchSnapshot {
	t.Helper()
	f.settle(t)
	started := slices.DeleteFunc(f.app.Events[events.SearchStarted](), func(e events.SearchStarted) bool { return e.Trigger != domain.TriggerRegrab })
	if len(started) != 1 {
		t.Fatalf("searches = %+v, want one REGRAB search", started)
	}
	return f.finished(t, started[0].Search)
}

// Seed #3 runs at a hundredth of its real timing: answers at 10 ms and 50 ms, a 600 ms timeout.
const (
	fastAnswer    = 10 * time.Millisecond
	slowAnswer    = 50 * time.Millisecond
	searchTimeout = 600 * time.Millisecond
	neverAnswers  = time.Hour
	waitForEvent  = 5 * time.Second
	quietPeriod   = 100 * time.Millisecond

	fastID, slowID, stuckID = 11, 12, 13
	gigabyte                = 1 << 30
	releaseSize             = 8 * gigabyte
	releaseSeeders          = 40
	movieImdb               = "tt15239678"
	movieTmdb               = domain.TmdbID(693134)
	acceptedName            = "Movie.Title.2024.1080p.WEB-DL.DDP5.1.H.264-GRP"
	rejectedName            = "Movie.Title.2024.720p.WEB-DL.DDP5.1.H.264-GRP"
)

var (
	idCaps = domain.TorznabCaps{
		MovieSearch: true,
		MovieParams: []domain.TorznabParam{domain.ParamQuery, domain.ParamIMDb, domain.ParamTMDB},
		Categories:  []int{2000, 2040, 5000},
	}
	imdbOnlyCaps = domain.TorznabCaps{
		MovieSearch: true,
		MovieParams: []domain.TorznabParam{domain.ParamQuery, domain.ParamIMDb},
	}
	titleOnlyCaps = domain.TorznabCaps{
		MovieSearch: true,
		MovieParams: []domain.TorznabParam{domain.ParamQuery, domain.ParamYear},
	}
)

// until waits for work of a search, which runs in goroutines of its own.
func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(waitForEvent); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't occur", what)
		}
	}
}

// waitFor blocks until n events of the type were published.
func waitFor[E any](t *testing.T, f searchFixture, n int) []E {
	t.Helper()
	until(t, fmt.Sprintf("%d %T", n, *new(E)), func() bool { return len(f.app.Events[E]()) >= n })
	return f.app.Events[E]()
}

type searchFixture struct {
	fixture
	quality   *services.QualityService
	searches  *services.SearchService
	downloads *services.DownloadService
	cutoff    *services.CutoffService
	title     domain.Title
}

func newSearchFixture(t *testing.T) searchFixture {
	t.Helper()
	f := searchFixture{fixture: newFixture(t)}
	f.quality, f.searches = f.app.Get[*services.QualityService](), f.app.Get[*services.SearchService]()
	f.downloads, f.cutoff = f.app.Get[*services.DownloadService](), f.app.Get[*services.CutoffService]()
	options := services.IndexerOptions{
		SyncInterval:  settings.Duration(services.DefaultIndexerSyncInterval),
		SearchTimeout: settings.Duration(searchTimeout),
		ResultCache:   settings.Duration(services.DefaultResultCache),
	}
	if err := services.IndexerOptionsKey.Set(context.Background(), f.store, options); err != nil {
		t.Fatal(err)
	}

	imdb := movieImdb
	f.title = domain.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindMovie, Name: "Movie Title", Year: 2024,
		External: domain.ExternalIDs{Tmdb: movieTmdb, Imdb: &imdb}, RuntimeMinutes: 120, Monitored: true, Released: true,
	}
	f.catalog.PutTitle(f.title)
	return f
}

func (f searchFixture) indexer(t *testing.T, id int, name string, caps domain.TorznabCaps, delay time.Duration, items ...domain.TorznabItem) {
	t.Helper()
	f.prowlarr.AddIndexer(healthy(id, name, caps))
	f.prowlarr.DelayIndexer(id, delay)
	f.prowlarr.SetResults(id, items...)
	f.sync(t)
}

// release is offered as a magnet; tests that need a .torrent set DownloadURL.
func release(name string) domain.TorznabItem {
	return domain.TorznabItem{GUID: name, Title: name, MagnetURI: magnet(name), SizeBytes: releaseSize,
		Seeders: releaseSeeders, DownloadVolumeFactor: 1, UploadVolumeFactor: 1}
}

func magnet(name string) string {
	sum := sha1.Sum([]byte(name))
	return "magnet:?xt=urn:btih:" + hex.EncodeToString(sum[:]) + "&dn=" + url.QueryEscape(name)
}

func (f searchFixture) start(t *testing.T) providers.SearchSnapshot {
	t.Helper()
	s, err := f.searches.Start(context.Background(), domain.SearchRequest{Title: f.title.ID, Trigger: domain.TriggerInteractive})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f searchFixture) completed(t *testing.T) events.SearchCompleted {
	t.Helper()
	return waitFor[events.SearchCompleted](t, f, 1)[0]
}

// finished waits until the search completed, and returns it.
func (f searchFixture) finished(t *testing.T, id domain.SearchID) (s providers.SearchSnapshot) {
	t.Helper()
	until(t, "the end of search "+string(id), func() bool {
		var err error
		if s, err = f.searches.Search(id); err != nil {
			t.Fatal(err)
		}
		return s.Completed
	})
	return s
}

// Seed acquisition #3.
func TestSearchStreamsOneResultPerIndexerAndTimesOut(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, fastID, "Fast", idCaps, fastAnswer, release(acceptedName))
	f.indexer(t, slowID, "Slow", idCaps, slowAnswer, release(rejectedName))
	f.indexer(t, stuckID, "Stuck", idCaps, neverAnswers)

	started := f.start(t)
	done := f.completed(t)
	time.Sleep(quietPeriod)

	got := f.app.Events[events.SearchResultsReceived]()
	statuses := map[string]events.IndexerRunStatus{}
	for _, r := range got {
		statuses[r.Indexer] = r.Status
	}
	if len(got) != 3 {
		t.Fatalf("got %d SearchResultsReceived, want 3: %+v", len(got), got)
	}
	want := map[string]events.IndexerRunStatus{"Fast": events.IndexerDone, "Slow": events.IndexerDone, "Stuck": events.IndexerFailed}
	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s = %s, want %s", name, statuses[name], status)
		}
	}
	if got[0].Indexer != "Fast" || got[1].Indexer != "Slow" {
		t.Errorf("order = %s, %s, want Fast then Slow", got[0].Indexer, got[1].Indexer)
	}
	if !slices.Equal(done.FailedIndexers, []string{"Stuck"}) || done.Search != started.ID {
		t.Errorf("SearchCompleted = %+v, want FailedIndexers [Stuck]", done)
	}
	if done.Total != 2 || done.Accepted != 1 {
		t.Errorf("counts total=%d accepted=%d, want 2 and 1", done.Total, done.Accepted)
	}

	startedEvents := f.app.Events[events.SearchStarted]()
	if len(startedEvents) != 1 {
		t.Fatalf("got %d SearchStarted, want 1", len(startedEvents))
	}
	if s := startedEvents[0]; s.Trigger != domain.TriggerInteractive || !s.Interactive || len(s.Indexers) != 3 {
		t.Errorf("SearchStarted = %+v", s)
	}
	if stuck := f.stored(t, stuckID); stuck.Status != domain.IndexerFailing || stuck.LastError == "" {
		t.Errorf("timed-out indexer stored as %s %q, want FAILING with the error", stuck.Status, stuck.LastError)
	}
}

func TestReleaseDecisionsCarryQualityFormatsAndRank(t *testing.T) {
	f := newSearchFixture(t)
	freeleech := release(acceptedName)
	freeleech.DownloadVolumeFactor = 0
	f.indexer(t, fastID, "Fast", idCaps, 0, freeleech, release(rejectedName))

	f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 1)[0]

	if len(got.Releases) != 2 {
		t.Fatalf("releases = %+v", got.Releases)
	}
	accepted, rejected := got.Releases[0], got.Releases[1]
	if accepted.Rank != 1 || len(accepted.Rejections) != 0 || !accepted.Freeleech || accepted.Quality.Name != "WEBDL-1080p" {
		t.Errorf("accepted = %+v", accepted)
	}
	if rejected.Rank != 0 || len(rejected.Rejections) == 0 || rejected.Rejections[0].Reason != domain.RejectQualityNotAllowed {
		t.Errorf("rejected = %+v", rejected)
	}
	if accepted.Indexer != "Fast" || accepted.Release == "" || accepted.Release == rejected.Release {
		t.Errorf("release IDs %q and %q, indexer %q", accepted.Release, rejected.Release, accepted.Indexer)
	}
}

func TestReleaseDecisionsCarryFeatures(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, fastID, "Fast", idCaps, 0, release("Movie.Title.2024.1080p.WEB-DL.DDP5.1.Atmos.DV.H.264-GRP"), release(acceptedName))

	f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 1)[0]

	if len(got.Releases) != 2 {
		t.Fatalf("releases = %+v", got.Releases)
	}
	if want := []domain.ReleaseFeature{domain.FeatureDolbyVision, domain.FeatureAtmos}; !slices.Equal(got.Releases[0].Features, want) {
		t.Errorf("features = %v, want %v", got.Releases[0].Features, want)
	}
	if got.Releases[1].Features == nil || len(got.Releases[1].Features) != 0 {
		t.Errorf("features = %#v, want an empty list", got.Releases[1].Features)
	}
}

func TestALateAnswerStillStreamsIntoAnOpenSearch(t *testing.T) {
	const lateAnswer = searchTimeout + 200*time.Millisecond
	f := newSearchFixture(t)
	f.indexer(t, slowID, "Late", idCaps, lateAnswer, release(acceptedName))

	started := f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 2)

	if got[0].Status != events.IndexerFailed || got[1].Status != events.IndexerDone || len(got[1].Releases) != 1 {
		t.Fatalf("events = %+v, want FAILED then a late DONE with the release", got)
	}
	snapshot, err := f.searches.Search(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Indexers[0].Status != events.IndexerDone || len(snapshot.Releases) != 1 {
		t.Errorf("snapshot = %+v, want the late answer cached", snapshot)
	}
	if late := f.stored(t, slowID); late.Status != domain.IndexerOK || late.LastOKAt == nil {
		t.Errorf("late indexer stored as %s, last ok %v", late.Status, late.LastOKAt)
	}
}

// Seed acquisition #6.
func TestInteractiveSearchNeverGrabsAndOverridePassesTheGrabCheck(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, fastID, "Fast", idCaps, 0, release(acceptedName), release(rejectedName))

	started := f.start(t)
	done := f.completed(t)
	time.Sleep(quietPeriod)

	if done.Outcome != events.OutcomeReleasesFound || done.Grabbed != nil {
		t.Errorf("SearchCompleted = %+v, want RELEASES_FOUND with no grab", done)
	}
	if n := len(f.app.Events[events.ReleaseGrabbed]()); n != 0 || f.qbit.Called(fakes.QBittorrentAddTorrent) != 0 {
		t.Errorf("an interactive search grabbed: %d ReleaseGrabbed", n)
	}

	snapshot, err := f.searches.Search(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	var rejected domain.ReleaseDecision
	for _, r := range snapshot.Releases {
		if len(r.Rejections) > 0 && r.Rejections[0].Reason == domain.RejectQualityNotAllowed {
			rejected = r
		}
	}
	ctx := context.Background()
	if _, err := f.downloads.Grab(ctx, started.ID, rejected.Release, false); !errors.Is(err, domain.ErrReleaseRejected) {
		t.Errorf("grab without override = %v, want ErrReleaseRejected", err)
	}
	if _, err := f.downloads.Grab(ctx, started.ID, "missing", true); !errors.Is(err, domain.ErrReleaseNotFound) {
		t.Errorf("grab of an unknown release = %v", err)
	}
	result, err := f.downloads.Grab(ctx, started.ID, rejected.Release, true)
	if err != nil || result.Status != domain.GrabChecking {
		t.Fatalf("grab with override = %+v, %v; want a magnet waiting for its check", result, err)
	}
	grabbed := waitFor[events.ReleaseGrabbed](t, f, 1)[0]
	if !grabbed.Override || grabbed.Download != *result.Download || grabbed.Trigger != domain.TriggerInteractive {
		t.Errorf("ReleaseGrabbed = %+v, want Override", grabbed)
	}
	if _, err := f.downloads.Grab(ctx, started.ID, rejected.Release, true); !errors.Is(err, domain.ErrAlreadyGrabbed) {
		t.Errorf("second grab = %v, want ErrAlreadyGrabbed", err)
	}
}

// Seed acquisition #23.
func TestQueriesUseSupportedIDsThenTitleAndYear(t *testing.T) {
	const imdbIndexer, titleIndexer = 21, 22
	f := newSearchFixture(t)
	f.indexer(t, imdbIndexer, "IMDb only", imdbOnlyCaps, 0, release(acceptedName))
	f.indexer(t, titleIndexer, "Title only", titleOnlyCaps, 0)

	f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 2)

	imdbQueries := f.prowlarr.Queries(imdbIndexer)
	if len(imdbQueries) != 1 || imdbQueries[0].Imdb != movieImdb || imdbQueries[0].Tmdb != 0 || imdbQueries[0].Query != "" {
		t.Errorf("IMDb-only indexer queries = %+v, want one imdbid query", imdbQueries)
	}
	titleQueries := f.prowlarr.Queries(titleIndexer)
	if len(titleQueries) != 1 || titleQueries[0].Query != "Movie Title" || titleQueries[0].Year == nil || *titleQueries[0].Year != 2024 || titleQueries[0].Imdb != "" {
		t.Errorf("title-only indexer queries = %+v, want title + year", titleQueries)
	}
	statuses := map[string]events.IndexerRunStatus{}
	for _, r := range got {
		statuses[r.Indexer] = r.Status
	}
	if statuses["Title only"] != events.IndexerSkipped || statuses["IMDb only"] != events.IndexerDone {
		t.Errorf("statuses = %v, want the title-only indexer SKIPPED", statuses)
	}
}

func TestAnEmptyIDSearchFallsBackToTheTitle(t *testing.T) {
	f := newSearchFixture(t)
	f.prowlarr.AddIndexer(healthy(fastID, "Fast", idCaps))
	f.prowlarr.SetResultsFunc(fastID, func(q clients.TorznabQuery) []domain.TorznabItem {
		if q.Query == "" {
			return nil
		}
		return []domain.TorznabItem{release(acceptedName)}
	})
	f.sync(t)

	f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 1)[0]

	queries := f.prowlarr.Queries(fastID)
	if len(queries) != 2 || queries[0].Tmdb != movieTmdb || queries[0].Imdb != movieImdb || queries[1].Query != "Movie Title 2024" {
		t.Errorf("queries = %+v, want ID then title with the year in the text", queries)
	}
	if got.Status != events.IndexerDone || len(got.Releases) != 1 {
		t.Errorf("result = %+v", got)
	}
	if !slices.Equal(queries[0].Categories, []int{2000, 2040}) {
		t.Errorf("categories = %v, want the movie ones from the caps", queries[0].Categories)
	}
}

func TestResultsAreCachedPerIndexerAndQuery(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, fastID, "Fast", idCaps, 0, release(acceptedName))

	f.start(t)
	waitFor[events.SearchCompleted](t, f, 1)
	f.start(t)
	second := waitFor[events.SearchResultsReceived](t, f, 2)[1]

	if n := len(f.prowlarr.Queries(fastID)); n != 1 {
		t.Errorf("Prowlarr was asked %d times, want once", n)
	}
	if len(second.Releases) != 1 {
		t.Errorf("second search got %+v, want the cached release", second)
	}
}

func TestCancelStopsInFlightQueries(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, stuckID, "Stuck", idCaps, neverAnswers)

	started := f.start(t)
	if err := f.searches.Cancel(started.ID); err != nil {
		t.Fatal(err)
	}
	done := f.completed(t)

	got := f.app.Events[events.SearchResultsReceived]()
	if len(got) != 1 || got[0].Status != events.IndexerFailed {
		t.Errorf("events = %+v, want the pending indexer FAILED", got)
	}
	if !slices.Equal(done.FailedIndexers, []string{"Stuck"}) {
		t.Errorf("SearchCompleted = %+v", done)
	}
	snapshot, err := f.searches.Search(started.ID)
	if err != nil || !snapshot.Cancelled || !snapshot.Completed {
		t.Errorf("snapshot = %+v, %v; want cancelled and completed", snapshot, err)
	}
	if stuck := f.stored(t, stuckID); stuck.Status != domain.IndexerOK {
		t.Errorf("a cancelled query marked the indexer %s", stuck.Status)
	}
}

func TestFailingIndexerIsRecordedAndReportsItsError(t *testing.T) {
	f := newSearchFixture(t)
	f.indexer(t, fastID, "Broken", idCaps, 0)
	f.prowlarr.FailIndexer(fastID, &clients.ErrIndexerFailed{Code: 429, Message: "Request limit reached"})

	f.start(t)
	got := waitFor[events.SearchResultsReceived](t, f, 1)[0]

	if got.Status != events.IndexerFailed || got.Message != "Request limit reached" {
		t.Errorf("result = %+v", got)
	}
	if stored := f.stored(t, fastID); stored.Status != domain.IndexerFailing || stored.LastError != "Request limit reached" || stored.FailingSince == nil {
		t.Errorf("stored = %+v", stored)
	}
}

func TestSearchWithoutIndexersCompletesAtOnce(t *testing.T) {
	f := newSearchFixture(t)
	tvOnly := domain.TorznabCaps{TVSearch: true, TVParams: []domain.TorznabParam{domain.ParamQuery}}
	f.indexer(t, fastID, "TV only", tvOnly, 0, release(acceptedName))

	started := f.start(t)
	done := f.completed(t)

	if len(started.Indexers) != 0 || done.Total != 0 || len(f.prowlarr.Queries(fastID)) != 0 {
		t.Errorf("snapshot %+v, completed %+v, want no indexer asked", started, done)
	}
}

func TestStartRejectsUnknownTitlesAndEpisodes(t *testing.T) {
	f := newSearchFixture(t)
	ctx := context.Background()

	_, err := f.searches.Start(ctx, domain.SearchRequest{Title: "missing", Trigger: domain.TriggerInteractive})
	if !errors.Is(err, domain.ErrTitleNotFound) {
		t.Errorf("unknown title = %v", err)
	}
	_, err = f.searches.Start(ctx, domain.SearchRequest{Title: f.title.ID, Episodes: []domain.EpisodeID{"e1"}, Trigger: domain.TriggerInteractive})
	if !errors.Is(err, domain.ErrInvalidSearch) {
		t.Errorf("movie with episodes = %v", err)
	}
	if _, err := f.searches.Search("missing"); !errors.Is(err, domain.ErrSearchNotFound) {
		t.Errorf("unknown search = %v", err)
	}
}

// completedDownload grabs a release and lets it finish in qBittorrent.
func (f searchFixture) completedDownload(t *testing.T, names ...string) domain.DownloadID {
	t.Helper()
	items := make([]domain.TorznabItem, 0, len(names))
	for _, name := range names {
		items = append(items, release(name))
	}
	s := f.searched(t, items...)
	id := f.startedMagnet(t, s, names[0], clients.TorrentFile{Path: "Movie.mkv", Size: 1, Priority: 1})
	f.qbit.Update(magnetHash(names[0]), finish(contentPath))
	f.poll(t)
	if d := f.download(t, id); d.State != domain.DownloadStateCompleted {
		t.Fatalf("download state = %s, want COMPLETED", d.State)
	}
	return id
}

func (f searchFixture) setSeeding(t *testing.T, mode domain.SeedingMode) {
	t.Helper()
	if err := services.SeedingModeKey.Set(context.Background(), f.store, mode); err != nil {
		t.Fatal(err)
	}
}

// overrideIndexer changes the settings of the indexer completedDownload searches; a later sync keeps them.
func (f searchFixture) overrideIndexer(t *testing.T, change func(*domain.IndexerSettings)) {
	t.Helper()
	f.indexer(t, fastID, "Fast", idCaps, 0)
	settings := services.DefaultIndexerSettings()
	change(&settings)
	if _, err := f.service.UpdateIndexer(context.Background(), fastID, settings); err != nil {
		t.Fatal(err)
	}
}

func (f searchFixture) checkGoals(t *testing.T) {
	t.Helper()
	if err := f.downloads.CheckSeedingGoals(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f searchFixture) downloadView(t *testing.T, id domain.DownloadID) services.DownloadView {
	t.Helper()
	views, err := f.downloads.Downloads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("download %s isn't in the Downloads tab", id)
	return services.DownloadView{}
}

// finishedDownload grabs a release and lets it finish in qBittorrent at contentPath.
func (f searchFixture) finishedDownload(t *testing.T, contentPath string) domain.DownloadID {
	t.Helper()
	s := f.searched(t, release(acceptedName))
	id := f.startedMagnet(t, s, acceptedName, clients.TorrentFile{Path: "Movie.mkv", Size: 1, Priority: 1})
	f.qbit.Update(magnetHash(acceptedName), finish(contentPath))
	f.poll(t)
	return id
}
