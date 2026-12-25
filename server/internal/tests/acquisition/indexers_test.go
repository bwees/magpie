package acquisition_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

const (
	nyaa   = 1
	beyond = 2
)

var (
	movieCaps = domain.TorznabCaps{
		MovieSearch: true,
		MovieParams: []domain.TorznabParam{domain.ParamQuery, domain.ParamIMDb},
		Categories:  []int{2000},
	}
	tvCaps = domain.TorznabCaps{
		TVSearch:   true,
		TVParams:   []domain.TorznabParam{domain.ParamQuery, domain.ParamTVDB},
		Categories: []int{5000},
	}
)

// logic has the services of Acquisition.
var logic = []any{
	services.NewCutoffService, services.NewDownloadService, services.NewIndexerService, services.NewQualityService,
	services.NewSearchService, services.NewTrashSyncService, providers.NewSearchQueue, providers.NewSearchRegistry,
}

var routes = []any{
	controllers.NewAutomaticSearchController, controllers.NewCutoffController, controllers.NewDownloadController,
	controllers.NewIndexerController, controllers.NewQualityController, controllers.NewSearchController, providers.NewFileGate,
}

// fixture is the complete Acquisition, with fakes for the outside systems.
type fixture struct {
	app      *apptest.App
	service  *services.IndexerService
	repo     *repositories.AcquisitionRepository
	store    *settings.Store
	prowlarr *fakes.Prowlarr
	qbit     *fakes.QBittorrent
	guides   *fakes.TrashGuides
	disk     *downloadDisk
	catalog  *seeds.Catalog
	library  *seeds.Library
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{
		prowlarr: fakes.NewProwlarr(), qbit: fakes.NewQBittorrent(), guides: fakes.NewTrashGuides(), disk: &downloadDisk{savePath: savePath},
	}
	f.app = apptest.New(t, slices.Concat(logic, routes, f.outside())...)
	f.catalog, f.library = seeds.NewCatalog(t, f.app.DB()), seeds.NewLibrary(t, f.app.DB())
	f.app.Settle() // the indexer sync of the start
	f.service, f.repo, f.store = f.app.Get[*services.IndexerService](), f.app.Get[*repositories.AcquisitionRepository](), f.app.Get[*settings.Store]()
	return f
}

// outside has the fakes of the outside systems.
func (f fixture) outside() []any {
	return []any{fakes.NewTMDB, apptest.Value(f.prowlarr), apptest.Value(f.qbit), apptest.Value(f.guides), apptest.Value(f.disk)}
}

func (f fixture) sync(t *testing.T) {
	t.Helper()
	if err := f.service.SyncIndexers(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) stored(t *testing.T, id int) domain.Indexer {
	t.Helper()
	ix, err := f.repo.Indexer(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func healthy(id int, name string, caps domain.TorznabCaps) domain.ProwlarrIndexer {
	return domain.ProwlarrIndexer{ID: id, Name: name, Privacy: domain.PrivacyPublic, Caps: &caps,
		Health: domain.ProwlarrHealth{AverageResponse: 420 * time.Millisecond}}
}

func TestTheIndexerSyncRunsAtTheStartAndThenFollowsItsSetting(t *testing.T) {
	f := newFixture(t)
	synced := func() int { return f.prowlarr.Called(fakes.ProwlarrIndexers) }
	if synced() != 1 {
		t.Errorf("%d syncs at the start, want one", synced())
	}
	f.app.Advance(time.Hour)
	if synced() != 2 {
		t.Errorf("%d syncs after an hour, want the second one", synced())
	}

	options := services.IndexerOptionsKey.Default
	options.SyncInterval = settings.Duration(6 * time.Hour)
	if err := f.service.SetIndexerOptions(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	f.app.Advance(5 * time.Hour)
	if synced() != 2 {
		t.Errorf("%d syncs before the new interval passed, want no new one", synced())
	}
	f.app.Advance(time.Hour)
	if synced() != 3 {
		t.Errorf("%d syncs after the new interval, want the third one", synced())
	}
}

func TestSyncAddsNewIndexersWithDefaults(t *testing.T) {
	f := newFixture(t)
	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))

	f.sync(t)

	ix := f.stored(t, nyaa)
	if ix.Settings != services.DefaultIndexerSettings() {
		t.Errorf("settings = %+v, want defaults", ix.Settings)
	}
	if ix.Settings.Priority != 25 || ix.Settings.SeedingOverride != domain.OverrideUseGlobal {
		t.Errorf("priority %d override %s, want 25 USE_GLOBAL", ix.Settings.Priority, ix.Settings.SeedingOverride)
	}
	if ix.Status != domain.IndexerOK || ix.LastOKAt == nil || ix.Name != "Nyaa" {
		t.Errorf("indexer = %+v", ix)
	}
	if !ix.Caps.TVSearch || !slices.Equal(ix.Caps.TVParams, tvCaps.TVParams) || ix.AverageResponse != 420*time.Millisecond {
		t.Errorf("caps or response not stored: %+v", ix)
	}
}

func TestSyncUpdatesCapsAndKeepsSettings(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.prowlarr.AddIndexer(healthy(beyond, "BHD", movieCaps))
	f.sync(t)
	ratio := 1.5
	custom := domain.IndexerSettings{Priority: 5, MinSeeders: 3, SeedingOverride: domain.OverrideSeedUntilGoals, SeedRatio: &ratio}
	if _, err := f.service.UpdateIndexer(ctx, beyond, custom); err != nil {
		t.Fatal(err)
	}

	both := movieCaps
	both.TVSearch, both.TVParams = tvCaps.TVSearch, tvCaps.TVParams
	f.prowlarr.AddIndexer(healthy(beyond, "BeyondHD", both))
	f.sync(t)

	ix := f.stored(t, beyond)
	if ix.Name != "BeyondHD" || !ix.Caps.TVSearch || !ix.Caps.MovieSearch {
		t.Errorf("indexer not refreshed: %+v", ix)
	}
	if ix.Settings.Priority != 5 || ix.Settings.MinSeeders != 3 || *ix.Settings.SeedRatio != ratio ||
		ix.Settings.SeedingOverride != domain.OverrideSeedUntilGoals {
		t.Errorf("settings = %+v, want the user's", ix.Settings)
	}
}

func TestSyncMarksRemovedIndexersGoneAndKeepsTheRow(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.prowlarr.AddIndexer(healthy(beyond, "BeyondHD", movieCaps))
	f.sync(t)
	if _, err := f.service.UpdateIndexer(ctx, nyaa, domain.IndexerSettings{Priority: 7, SeedingOverride: domain.OverrideDontSeed}); err != nil {
		t.Fatal(err)
	}

	f.prowlarr.RemoveIndexer(nyaa)
	f.sync(t)

	gone := f.stored(t, nyaa)
	if gone.Status != domain.IndexerGone || gone.Settings.Priority != 7 || gone.Name != "Nyaa" {
		t.Errorf("removed indexer = %+v, want GONE with its settings", gone)
	}
	list, err := f.service.Indexers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Indexers) != 1 || list.Indexers[0].ProwlarrID != beyond {
		t.Errorf("listed %+v, want only BeyondHD", list.Indexers)
	}

	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.sync(t)
	back := f.stored(t, nyaa)
	if back.Status != domain.IndexerOK || back.Settings.Priority != 7 {
		t.Errorf("returning indexer = %+v, want OK with its old settings", back)
	}
}

func TestSyncShowsRepeatedFailuresWithTheLastError(t *testing.T) {
	f := newFixture(t)
	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.sync(t)

	since := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	f.prowlarr.AddIndexer(domain.ProwlarrIndexer{ID: nyaa, Name: "Nyaa", Privacy: domain.PrivacyPublic,
		Health: domain.ProwlarrHealth{Error: "blocked by CloudFlare Protection", FailingSince: &since}})
	f.sync(t)

	failing := f.stored(t, nyaa)
	if failing.Status != domain.IndexerFailing || failing.LastError != "blocked by CloudFlare Protection" {
		t.Errorf("indexer = %+v, want FAILING with the error", failing)
	}
	if failing.FailingSince == nil || !failing.FailingSince.Equal(since) {
		t.Errorf("failing since = %v, want %v", failing.FailingSince, since)
	}
	if !failing.Caps.TVSearch {
		t.Error("caps were lost while the caps call failed")
	}
	if failing.LastOKAt == nil {
		t.Error("last OK was cleared")
	}

	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.sync(t)
	recovered := f.stored(t, nyaa)
	if recovered.Status != domain.IndexerOK || recovered.LastError != "" || recovered.FailingSince != nil {
		t.Errorf("recovered indexer = %+v", recovered)
	}
}

func TestSyncFailureChangesNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.sync(t)

	f.prowlarr.FailNext(fakes.ProwlarrIndexers, clients.ErrDownloadServiceUnavailable)
	f.prowlarr.RemoveIndexer(nyaa)
	if err := f.service.SyncIndexers(ctx); !errors.Is(err, clients.ErrDownloadServiceUnavailable) {
		t.Fatalf("sync error = %v, want ErrUnavailable", err)
	}

	if ix := f.stored(t, nyaa); ix.Status != domain.IndexerOK {
		t.Errorf("status = %s after a failed sync, want OK", ix.Status)
	}
	list, err := f.service.Indexers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(list.LastSync.Err, clients.ErrDownloadServiceUnavailable) || list.LastSync.At.IsZero() {
		t.Errorf("last sync = %+v, want the failure", list.LastSync)
	}
}

func TestUpdateIndexerValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.prowlarr.AddIndexer(healthy(nyaa, "Nyaa", tvCaps))
	f.sync(t)
	ratio, tooMuchRatio := 2.0, 100.5
	days, tooManyDays := 14, 366

	valid := []domain.IndexerSettings{
		{Priority: 1, MinSeeders: 0, SeedingOverride: domain.OverrideUseGlobal},
		{Priority: 50, MinSeeders: 100, SeedingOverride: domain.OverrideSeedUntilGoals, SeedRatio: &ratio, SeedDays: &days},
	}
	for _, s := range valid {
		if _, err := f.service.UpdateIndexer(ctx, nyaa, s); err != nil {
			t.Errorf("UpdateIndexer(%+v) = %v", s, err)
		}
	}

	invalid := []domain.IndexerSettings{
		{Priority: 0, SeedingOverride: domain.OverrideUseGlobal},
		{Priority: 51, SeedingOverride: domain.OverrideUseGlobal},
		{Priority: 25, MinSeeders: -1, SeedingOverride: domain.OverrideUseGlobal},
		{Priority: 25, SeedingOverride: "SOMETIMES"},
		{Priority: 25, SeedingOverride: domain.OverrideUseGlobal, SeedRatio: &tooMuchRatio},
		{Priority: 25, SeedingOverride: domain.OverrideUseGlobal, SeedDays: &tooManyDays},
	}
	for _, s := range invalid {
		if _, err := f.service.UpdateIndexer(ctx, nyaa, s); !errors.Is(err, domain.ErrInvalidIndexerSettings) {
			t.Errorf("UpdateIndexer(%+v) = %v, want ErrInvalidIndexerSettings", s, err)
		}
	}

	if _, err := f.service.UpdateIndexer(ctx, 99, services.DefaultIndexerSettings()); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown indexer error = %v, want ErrNotFound", err)
	}
}

func TestIndexerOptionsValidate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	options, err := f.service.IndexerOptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if options.SyncInterval.Std() != time.Hour || options.SearchTimeout.Std() != 60*time.Second || options.ResultCache.Std() != 30*time.Minute {
		t.Errorf("defaults = %+v", options)
	}

	options.ResultCache = 0
	if err := f.service.SetIndexerOptions(ctx, options); err != nil {
		t.Errorf("turning the cache off: %v", err)
	}

	invalid := []services.IndexerOptions{
		{SyncInterval: settings.Duration(time.Hour), SearchTimeout: settings.Duration(9 * time.Second)},
		{SyncInterval: settings.Duration(time.Hour), SearchTimeout: settings.Duration(121 * time.Second)},
		{SyncInterval: settings.Duration(time.Hour), SearchTimeout: settings.Duration(time.Minute), ResultCache: settings.Duration(121 * time.Minute)},
		{SyncInterval: settings.Duration(time.Minute), SearchTimeout: settings.Duration(time.Minute)},
	}
	for _, o := range invalid {
		if err := f.service.SetIndexerOptions(ctx, o); !errors.Is(err, services.ErrInvalidIndexerOptions) {
			t.Errorf("SetIndexerOptions(%+v) = %v, want ErrInvalidIndexerOptions", o, err)
		}
	}
}
