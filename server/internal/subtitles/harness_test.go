package subtitles_test

import (
	"context"
	"testing"
	"time"

	catalogapi "magpie/internal/catalog/api"
	catalogtest "magpie/internal/catalog/api/contracttest"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	librarytest "magpie/internal/library/api/contracttest"
	"magpie/internal/platform/access"
	"magpie/internal/platform/apptest"
	"magpie/internal/platform/db"
	"magpie/internal/subtitles"
	"magpie/internal/subtitles/api"
	"magpie/internal/subtitles/fakes"
)

const (
	english  domain.Language = "en"
	spanish  domain.Language = "es"
	japanese domain.Language = "ja"

	showTmdb domain.TmdbID = 1399
	showYear               = 2011
	duneTmdb domain.TmdbID = 438631
	duneYear               = 2021

	showRelease = "Show.2011.S01E02.1080p.WEB-DL.DDP5.1.H.264-GRP"
	duneRelease = "Dune.2021.1080p.WEB-DL.DDP5.1.H.264-FLUX"
	showHash    = "8e245d9679d31e12"
	duneHash    = "61f7751fc2a72bfb"

	episodeVideo = "/tv/Show (2011)/Season 01/Show S01E02.mkv"
	movieVideo   = "/movies/Dune (2021)/Dune (2021).mkv"

	syncOffset = 1200 * time.Millisecond
)

var (
	srt       = []byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n")
	betterSRT = []byte("1\n00:00:01,500 --> 00:00:02,500\nHello there\n")
)

type harness struct {
	t        *testing.T
	ctx      context.Context
	app      *apptest.App
	catalog  *catalogtest.Fake
	library  *librarytest.Fake
	os       *fakes.OpenSubtitles
	syncer   *fakes.Syncer
	sidecars *fakes.SidecarFiles
	service  *subtitles.Service

	show, movie catalogapi.Title
	episode     catalogapi.Episode
}

func newHarness(t *testing.T, global ...domain.Language) *harness {
	t.Helper()
	imdb := "tt0944947"
	show := catalogapi.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindSeries, Name: "Show", Year: showYear,
		External: domain.ExternalIDs{Tmdb: showTmdb, Imdb: &imdb}, OriginalLanguage: english,
	}
	movie := catalogapi.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindMovie, Name: "Dune", Year: duneYear,
		External: domain.ExternalIDs{Tmdb: duneTmdb}, OriginalLanguage: english,
	}
	episode := catalogapi.Episode{
		ID: domain.NewID[domain.EpisodeID](), Title: show.ID, Season: 1, Number: 2, AiredSeason: 1, AiredNumber: 2,
	}
	var langs []catalogapi.WantedLanguage
	for _, l := range global {
		langs = append(langs, catalogapi.WantedLanguage{Language: l})
	}
	h := &harness{
		t: t, ctx: context.Background(),
		catalog: catalogtest.NewFake(catalogtest.Fixture{
			Titles: []catalogapi.Title{show, movie}, Episodes: []catalogapi.Episode{episode}, GlobalLanguages: langs,
		}),
		library: librarytest.NewFake(librarytest.Fixture{}),
		os:      fakes.NewOpenSubtitles(), syncer: fakes.NewSyncer(), sidecars: fakes.NewSidecarFiles(),
		show: show, movie: movie, episode: episode,
	}
	h.app = apptest.New(t, []db.MigrationSet{subtitles.Migrations()},
		subtitles.NewRepository, subtitles.NewService, subtitles.NewController,
		apptest.Value(h.catalog), apptest.Value(h.library), apptest.Value(h.os), apptest.Value(h.syncer), apptest.Value(h.sidecars),
		apptest.Value(access.NewFileGate(nil)),
	)
	h.service = h.app.Get[*subtitles.Service]()
	h.syncer.SetOffset(episodeVideo, syncOffset)
	h.syncer.SetOffset(movieVideo, syncOffset)
	return h
}

// setWhisper turns the Whisper fallback on or off. With it off, a track nothing was found for ends MISSING.
func (h *harness) setWhisper(enabled bool) {
	h.t.Helper()
	cfg, err := h.service.Settings(h.ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	cfg.WhisperEnabled = enabled
	if err := h.service.SetSettings(h.ctx, cfg); err != nil {
		h.t.Fatal(err)
	}
}

// episodeFile is S01E02 of the show, as Library stores it.
func (h *harness) episodeFile(streams ...libraryapi.Stream) libraryapi.MediaFile {
	return libraryapi.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: h.show.ID, Path: episodeVideo, ReleaseName: showRelease,
		OSHash: showHash, Episodes: []domain.EpisodeRef{{Episode: h.episode.ID, Season: 1, Number: 2}},
		MediaInfo: libraryapi.MediaInfo{Streams: streams}, ImportedAt: h.app.Now(),
	}
}

func (h *harness) movieFile(streams ...libraryapi.Stream) libraryapi.MediaFile {
	return libraryapi.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: h.movie.ID, Path: movieVideo, ReleaseName: duneRelease,
		OSHash: duneHash, MediaInfo: libraryapi.MediaInfo{Streams: streams}, ImportedAt: h.app.Now(),
	}
}

func (h *harness) episodeQuery(lang domain.Language) subtitles.SearchQuery {
	return subtitles.SearchQuery{MovieHash: showHash, Tmdb: showTmdb, Imdb: "tt0944947", Season: 1, Episode: 2, Language: lang}
}

func (h *harness) movieQuery(lang domain.Language) subtitles.SearchQuery {
	return subtitles.SearchQuery{MovieHash: duneHash, Tmdb: duneTmdb, Language: lang}
}

// perfectEpisode is a hash-verified English subtitle for S01E02.
func perfectEpisode(fileID int64, lang domain.Language) subtitles.Candidate {
	return subtitles.Candidate{
		FileID: fileID, Language: lang, ReleaseName: showRelease, HashMatch: true,
		Tmdb: showTmdb, Year: showYear, Season: 1, Episode: 2,
	}
}

// imported stores the file in Library, delivers FileImported and waits for the search.
func (h *harness) imported(f libraryapi.MediaFile, sidecars ...libraryapi.Sidecar) {
	h.t.Helper()
	h.library.Put(librarytest.StoredFile{File: f})
	h.app.Deliver(h.t, libraryapi.FileImported{
		MediaFile: f.ID, Title: f.Title, Episodes: f.Episodes, Path: f.Path, ReleaseName: f.ReleaseName,
		OSHash: f.OSHash, MediaInfo: f.MediaInfo, Sidecars: sidecars, Origin: domain.OriginDownload,
	})
}

func (h *harness) sweep() {
	h.t.Helper()
	if err := h.service.Sweep(h.ctx); err != nil {
		h.t.Fatal(err)
	}
	h.app.Settle()
}

func (h *harness) view(file domain.MediaFileID) subtitles.FileView {
	h.t.Helper()
	v, err := h.service.File(h.ctx, file)
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

// coverage returns the status of each wanted track, keyed by language (forced tracks get a "+forced" suffix).
func (h *harness) coverage(file domain.MediaFileID) map[string]api.CoverageStatus {
	h.t.Helper()
	got, err := h.app.Get[*subtitles.Repository]().Coverage(h.ctx, file)
	if err != nil {
		h.t.Fatal(err)
	}
	out := map[string]api.CoverageStatus{}
	for _, c := range got {
		key := string(c.Language)
		if c.Forced {
			key += "+forced"
		}
		out[key] = c.Status
	}
	return out
}

// searched lists the files of the search jobs, in order.
func (h *harness) searched() []domain.MediaFileID {
	files := []domain.MediaFileID{}
	for _, job := range h.app.Jobs[subtitles.SearchFile]() {
		files = append(files, job.MediaFile)
	}
	return files
}
