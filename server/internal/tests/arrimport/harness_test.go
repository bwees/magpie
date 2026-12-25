package arrimport_test

import (
	"context"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/arrimport"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/domain"
	"magpie/internal/workflows"
)

const (
	sonarrVersion = "4.0.20.3014"
	radarrVersion = "6.4.4.10685"

	conclaveTmdb domain.TmdbID = 974576
	blueyTmdb    domain.TmdbID = 82728
	fireflyTmdb  domain.TmdbID = 1437
	blueyTvdb                  = 371980
	fireflyTvdb                = 78874
	fireflyDVD                 = "firefly-dvd"

	conclaveID = 40
	blueyID    = 1
	fireflyID  = 2

	sonarrRemux1080p = 20
	sonarrWebDL1080p = 3
	sonarrHDTV1080p  = 9
	bluray1080p      = 7
	blurayRawSource  = "7"

	hdProfileID   = 4
	hdProfileName = "HD-1080p"
	remuxFormatID = 3

	blockedRelease = "Bluey.2018.S01E02.1080p.WEB-DL-BAD"
	grabbedHash    = "ABCDEF0123456789ABCDEF0123456789ABCDEF01"
	prowlarrSource = "Tracker (Prowlarr)"

	tvFrom     = "/tv"
	tvTo       = "/data/tv"
	moviesFrom = "/movies"
	moviesTo   = "/data/movies"
)

var addedAt = time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)

type harness struct {
	t           *testing.T
	app         *apptest.App
	service     *workflows.ArrImportWorkflow
	arr         *fakes.Arr
	tmdb        *fakes.ArrImportTMDB
	disk        *fakes.Disk
	catalog     *titleImporter
	acquisition *qualityImporter
	library     *fileImporter
	activity    *timelineImporter
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t: t, arr: fakes.NewArr(), tmdb: fakes.NewArrImportTMDB(), disk: fakes.NewDisk(),
		catalog:     newTitleImporter(map[domain.TmdbID]map[int]int{blueyTmdb: {1: 2}, fireflyTmdb: {1: 4, 2: 4}}),
		acquisition: newQualityImporter(),
		library:     newFileImporter(conclaveVideoTo, blueyVideoTo, fireflyVideoTo),
		activity:    &timelineImporter{},
	}
	h.app = apptest.New(t, workflows.NewArrImportWorkflow, controllers.NewArrImportController, apptest.Value(h.arr), apptest.Value(h.tmdb), apptest.Value(h.disk), fakes.NewTMDB,
		apptest.Value(workflows.Importers{Catalog: h.catalog, Acquisition: h.acquisition, Library: h.library, Activity: h.activity}))
	h.service = h.app.Get[*workflows.ArrImportWorkflow]()
	h.arr.Put(sonarrLibrary())
	h.arr.Put(radarrLibrary())
	h.putTMDB()
	for _, folder := range []string{tvTo, moviesTo} {
		h.disk.AddFolder(folder)
	}
	for _, file := range []string{conclaveVideoTo, blueyVideoTo, fireflyVideoTo} {
		h.disk.AddFile(file)
	}
	return h
}

var (
	conclaveVideo   = moviesFrom + "/Conclave (2024)/Conclave.2024.1080p.BluRay.x264-GRP.mkv"
	conclaveVideoTo = moviesTo + "/Conclave (2024)/Conclave.2024.1080p.BluRay.x264-GRP.mkv"
	blueyVideo      = tvFrom + "/Bluey/Season 01/Bluey.S01E01.mkv"
	blueyVideoTo    = tvTo + "/Bluey/Season 01/Bluey.S01E01.mkv"
	fireflyVideo    = tvFrom + "/Firefly/Season 02/Firefly.S02E01.mkv"
	fireflyVideoTo  = tvTo + "/Firefly/Season 02/Firefly.S02E01.mkv"
)

func quality(id int) arrimport.ArrProfileItem {
	return arrimport.ArrProfileItem{QualityID: id, Allowed: true}
}

func sonarrLibrary() arrimport.ArrLibrary {
	bluey := arrimport.ArrSeries{
		ID: blueyID, Title: "Bluey", Year: 2018, TvdbID: blueyTvdb, QualityProfileID: hdProfileID, Monitored: true,
		Path: tvFrom + "/Bluey", SeriesType: arrimport.SeriesTypeStandard, Added: addedAt,
		Episodes: []arrimport.ArrEpisode{
			{ID: 101, SeasonNumber: 1, EpisodeNumber: 1, Monitored: true, EpisodeFileID: 11},
			{ID: 102, SeasonNumber: 1, EpisodeNumber: 2, Monitored: true},
		},
		Files: []arrimport.ArrFile{{ID: 11, Path: blueyVideo, Size: 1, QualityID: sonarrRemux1080p, Revision: 1, SceneName: "Bluey.2018.S01E01.1080p.BluRay.REMUX-GRP"}},
	}
	firefly := arrimport.ArrSeries{
		ID: fireflyID, Title: "Firefly", Year: 2002, TmdbID: int(fireflyTmdb), TvdbID: fireflyTvdb, QualityProfileID: hdProfileID,
		Monitored: true, Path: tvFrom + "/Firefly", SeriesType: arrimport.SeriesTypeStandard, Added: addedAt,
		Files: []arrimport.ArrFile{{ID: 21, Path: fireflyVideo, Size: 1, QualityID: sonarrWebDL1080p, Revision: 1}},
	}
	for i := range 8 {
		season, number := 1+i/4, 1+i%4
		e := arrimport.ArrEpisode{ID: 201 + i, SeasonNumber: season, EpisodeNumber: number, Monitored: true}
		if season == 2 && number == 1 {
			e.EpisodeFileID = 21
		}
		firefly.Episodes = append(firefly.Episodes, e)
	}
	return arrimport.ArrLibrary{
		App: arrimport.AppSonarr, Version: sonarrVersion,
		Series:      []arrimport.ArrSeries{bluey, firefly},
		RootFolders: []arrimport.ArrRootFolder{{ID: 1, Path: tvFrom}},
		QualityProfiles: []arrimport.ArrQualityProfile{{
			ID: hdProfileID, Name: hdProfileName, UpgradeAllowed: true, Cutoff: bluray1080p,
			Items:       []arrimport.ArrProfileItem{quality(sonarrHDTV1080p), quality(sonarrWebDL1080p), quality(bluray1080p)},
			FormatItems: []arrimport.ArrFormatScore{{Format: remuxFormatID, Score: 100}},
		}},
		CustomFormats: []arrimport.ArrCustomFormat{{ID: remuxFormatID, Name: "Remux", Specs: []arrimport.ArrSpec{
			{Name: "BlurayRaw", Implementation: arrimport.ImplSource, Value: blurayRawSource},
		}}},
		Blocklist: []arrimport.ArrBlocklistItem{{
			ID: 601, SeriesID: blueyID, EpisodeIDs: []int{102}, SourceTitle: blockedRelease, Protocol: arrimport.ProtocolTorrent,
			Indexer: prowlarrSource, Date: addedAt,
		}},
		History: []arrimport.ArrHistoryItem{
			{ID: 501, SeriesID: blueyID, EpisodeID: 102, SourceTitle: blockedRelease, EventType: arrimport.HistoryGrabbed, Date: addedAt,
				Data: map[string]string{arrimport.HistoryDataTorrentInfoHash: grabbedHash, arrimport.HistoryDataIndexer: prowlarrSource}},
			{ID: 502, SeriesID: blueyID, EpisodeID: 102, SourceTitle: blockedRelease, EventType: arrimport.HistoryDownloadFailed, Date: addedAt.Add(time.Hour),
				Data: map[string]string{arrimport.HistoryDataMessage: "stalled"}},
		},
	}
}

func radarrLibrary() arrimport.ArrLibrary {
	return arrimport.ArrLibrary{
		App: arrimport.AppRadarr, Version: radarrVersion,
		Movies: []arrimport.ArrMovie{{
			ID: conclaveID, Title: "Conclave", Year: 2024, TmdbID: int(conclaveTmdb), ImdbID: "tt20215234", Path: moviesFrom + "/Conclave (2024)",
			QualityProfileID: hdProfileID, Monitored: true, Added: addedAt,
			File: &arrimport.ArrFile{ID: 41, Path: conclaveVideo, Size: 1, QualityID: bluray1080p, Revision: 1, SceneName: "Conclave.2024.1080p.BluRay.x264-GRP"},
		}},
		RootFolders: []arrimport.ArrRootFolder{{ID: 1, Path: moviesFrom}},
		QualityProfiles: []arrimport.ArrQualityProfile{{
			ID: hdProfileID, Name: hdProfileName, UpgradeAllowed: true, Cutoff: bluray1080p,
			Items: []arrimport.ArrProfileItem{quality(sonarrWebDL1080p), quality(bluray1080p)},
		}},
	}
}

func tmdbSeason(series domain.TmdbID, number, count int, firstID int64) arrimport.TmdbSeason {
	season := arrimport.TmdbSeason{Number: number}
	for n := 1; n <= count; n++ {
		season.Episodes = append(season.Episodes, arrimport.TmdbEpisode{ID: firstID + int64(n-1), Season: number, Number: n})
	}
	return season
}

// putTMDB stores Bluey (one season of two) and Firefly, which TMDB airs as one season of eight but whose
// DVD order is Sonarr's two seasons of four.
func (h *harness) putTMDB() {
	blueyTvdbID := "371980"
	h.tmdb.PutSeries(arrimport.TmdbSeries{TmdbCandidate: arrimport.TmdbCandidate{Tmdb: blueyTmdb, Kind: domain.MediaKindSeries, Name: "Bluey", Year: 2018}, Tvdb: &blueyTvdbID},
		tmdbSeason(blueyTmdb, 1, 2, 1001))
	h.tmdb.PutFind(arrimport.FindTvdb, blueyTvdbID, arrimport.TmdbFound{Series: []arrimport.TmdbCandidate{{Tmdb: blueyTmdb, Kind: domain.MediaKindSeries, Name: "Bluey"}}})

	fireflyTvdbID := "78874"
	h.tmdb.PutSeries(arrimport.TmdbSeries{TmdbCandidate: arrimport.TmdbCandidate{Tmdb: fireflyTmdb, Kind: domain.MediaKindSeries, Name: "Firefly", Year: 2002}, Tvdb: &fireflyTvdbID},
		tmdbSeason(fireflyTmdb, 1, 8, 2001))
	dvd := arrimport.TmdbGroup{ID: fireflyDVD, Name: "DVD Order", Type: arrimport.GroupDVD}
	for order := 1; order <= 2; order++ {
		season := arrimport.TmdbGroupSeason{Order: order}
		for i := range 4 {
			season.Episodes = append(season.Episodes, arrimport.TmdbGroupEntry{Episode: 2001 + int64((order-1)*4+i), Order: i})
		}
		dvd.Seasons = append(dvd.Seasons, season)
	}
	h.tmdb.PutGroup(fireflyTmdb, dvd)
	h.tmdb.PutGroup(fireflyTmdb, arrimport.TmdbGroup{ID: "firefly-tv", Name: "TV Order", Type: arrimport.GroupTV, Seasons: []arrimport.TmdbGroupSeason{{Order: 1}}})
}

// run waits for the dry run or the commit, which can fail.
func (h *harness) run() {
	h.t.Helper()
	h.app.GaveUp()
}

func (h *harness) state() arrimport.Session {
	h.t.Helper()
	s, err := h.service.State(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

// connect connects both apps and points their root folders at the server's paths.
func (h *harness) connect() {
	h.t.Helper()
	ctx := context.Background()
	for _, app := range arrimport.Apps {
		if _, err := h.service.Connect(ctx, workflows.ConnectRequest{App: app, Connection: arrimport.Connection{URL: "http://" + string(app), APIKey: "key"}}); err != nil {
			h.t.Fatal(err)
		}
	}
	paths := []arrimport.PathRewrite{{App: arrimport.AppSonarr, From: tvFrom, To: tvTo}, {App: arrimport.AppRadarr, From: moviesFrom, To: moviesTo}}
	if _, err := h.service.SetPaths(ctx, paths); err != nil {
		h.t.Fatal(err)
	}
}

// dryRun connects and runs the dry run to its report.
func (h *harness) dryRun() *arrimport.Plan {
	h.t.Helper()
	h.connect()
	if _, err := h.service.StartDryRun(context.Background()); err != nil {
		h.t.Fatal(err)
	}
	h.run()
	s := h.state()
	if s.Phase != arrimport.PhaseReview || s.Plan == nil {
		h.t.Fatalf("dry run ended in %s (%s), want REVIEW with a plan", s.Phase, s.Error)
	}
	return s.Plan
}

// clearReviews settles every queue with its default and confirms the cutover.
func (h *harness) clearReviews() {
	h.t.Helper()
	ctx := context.Background()
	for _, q := range arrimport.ReviewQueues {
		if _, err := h.service.SkipQueue(ctx, q); err != nil {
			h.t.Fatal(err)
		}
	}
	if _, err := h.service.SetCutover(ctx, true); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) commit() arrimport.Session {
	h.t.Helper()
	if _, err := h.service.StartCommit(context.Background()); err != nil {
		h.t.Fatal(err)
	}
	h.run()
	return h.state()
}

func titleOf(plan *arrimport.Plan, source domain.SourceKey) arrimport.PlannedTitle {
	for _, t := range plan.Titles {
		if t.Source == source {
			return t
		}
	}
	return arrimport.PlannedTitle{}
}

func (h *harness) recordedDryRun() *arrimport.Plan {
	h.t.Helper()
	ctx := context.Background()
	for _, app := range arrimport.Apps {
		if _, err := h.service.Connect(ctx, workflows.ConnectRequest{App: app, Connection: arrimport.Connection{URL: "http://arr"}}); err != nil {
			h.t.Fatal(err)
		}
	}
	if _, err := h.service.StartDryRun(ctx); err != nil {
		h.t.Fatal(err)
	}
	h.run()
	s := h.state()
	if s.Plan == nil {
		h.t.Fatalf("dry run ended in %s: %s", s.Phase, s.Error)
	}
	return s.Plan
}
