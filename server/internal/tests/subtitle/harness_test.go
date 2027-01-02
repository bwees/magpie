package subtitle_test

import (
	"context"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/controllers"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
)

// as is a client of an admin, or of a user without permissions.
func (h *harness) as(admin bool) *gussettest.Client {
	return h.app.As(domain.Principal{User: domain.NewID[domain.UserID](), Admin: admin})
}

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
	catalog  *seeds.Catalog
	library  *seeds.Library
	os       *fakes.OpenSubtitles
	syncer   *fakes.Syncer
	sidecars *fakes.SidecarFiles
	service  *services.SubtitleService

	show, movie domain.Title
	episode     domain.Episode
}

func newHarness(t *testing.T, global ...domain.Language) *harness {
	t.Helper()
	imdb := "tt0944947"
	show := domain.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindSeries, Name: "Show", Year: showYear,
		External: domain.ExternalIDs{Tmdb: showTmdb, Imdb: &imdb}, OriginalLanguage: english,
	}
	movie := domain.Title{
		ID: domain.NewID[domain.TitleID](), Kind: domain.MediaKindMovie, Name: "Dune", Year: duneYear,
		External: domain.ExternalIDs{Tmdb: duneTmdb}, OriginalLanguage: english,
	}
	episode := domain.Episode{
		ID: domain.NewID[domain.EpisodeID](), Title: show.ID, Season: 1, Number: 2, AiredSeason: 1, AiredNumber: 2,
	}
	h := &harness{
		t: t, ctx: context.Background(), os: fakes.NewOpenSubtitles(), syncer: fakes.NewSyncer(), sidecars: fakes.NewSidecarFiles(),
		show: show, movie: movie, episode: episode,
	}
	h.app = apptest.New(t, services.NewSubtitleService, controllers.NewSubtitleController,
		apptest.Value(h.os), apptest.Value(h.syncer), apptest.Value(h.sidecars), apptest.Value(fakes.NewTMDB()), apptest.Value(providers.NewFileGate(nil)),
	)
	h.service = h.app.Get[*services.SubtitleService]()
	h.catalog, h.library = seeds.NewCatalog(t, h.app.DB()), seeds.NewLibrary(t, h.app.DB())
	h.catalog.PutTitle(show)
	h.catalog.PutTitle(movie)
	h.catalog.PutEpisode(episode)
	h.catalog.SetGlobalLanguages(languages(global...))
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
func (h *harness) episodeFile(streams ...domain.Stream) domain.MediaFile {
	return domain.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: h.show.ID, RootFolder: "/tv", Path: episodeVideo, ReleaseName: showRelease,
		OSHash: showHash, Episodes: []domain.EpisodeRef{{Episode: h.episode.ID, Season: 1, Number: 2}},
		MediaInfo: domain.MediaInfo{Streams: append(streams, domain.Stream{Kind: domain.StreamAudio})}, ImportedAt: h.app.Now(),
	}
}

func (h *harness) movieFile(streams ...domain.Stream) domain.MediaFile {
	return domain.MediaFile{
		ID: domain.NewID[domain.MediaFileID](), Title: h.movie.ID, RootFolder: "/movies", Path: movieVideo, ReleaseName: duneRelease,
		OSHash: duneHash, MediaInfo: domain.MediaInfo{Streams: append(streams, domain.Stream{Kind: domain.StreamAudio})}, ImportedAt: h.app.Now(),
	}
}

func (h *harness) episodeQuery(lang domain.Language) clients.SubtitleQuery {
	return clients.SubtitleQuery{MovieHash: showHash, Tmdb: showTmdb, Imdb: "tt0944947", Season: 1, Episode: 2, Language: lang}
}

func (h *harness) movieQuery(lang domain.Language) clients.SubtitleQuery {
	return clients.SubtitleQuery{MovieHash: duneHash, Tmdb: duneTmdb, Language: lang}
}

// perfectEpisode is a hash-verified English subtitle for S01E02.
func perfectEpisode(fileID int64, lang domain.Language) domain.SubtitleCandidate {
	return domain.SubtitleCandidate{
		FileID: fileID, Language: lang, ReleaseName: showRelease, HashMatch: true,
		Tmdb: showTmdb, Year: showYear, Season: 1, Episode: 2,
	}
}

// imported stores the file in Library, delivers FileImported and waits for the search.
func (h *harness) imported(f domain.MediaFile, sidecars ...events.Sidecar) {
	h.t.Helper()
	h.library.Put(f, "")
	h.app.Deliver(h.t, events.FileImported{
		MediaFile: f.ID, Title: f.Title, Episodes: f.Episodes, Path: f.Path, ReleaseName: f.ReleaseName,
		OSHash: f.OSHash, MediaInfo: f.MediaInfo, Sidecars: sidecars, Origin: domain.OriginDownload,
	})
}

// seedQuota stores what OpenSubtitles last said about the daily quota.
func (h *harness) seedQuota(remaining int, resetAt time.Time) {
	h.t.Helper()
	err := h.app.DB().Write(h.ctx, func(ctx context.Context) error {
		return h.app.Get[*repositories.SubtitleRepository]().SaveSession(ctx, models.SubtitleSessionRow{DownloadsRemaining: &remaining, ResetAt: &resetAt})
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) sweep() {
	h.t.Helper()
	if err := h.service.Sweep(h.ctx); err != nil {
		h.t.Fatal(err)
	}
	h.app.Settle()
}

func (h *harness) view(file domain.MediaFileID) services.FileView {
	h.t.Helper()
	v, err := h.service.File(h.ctx, file)
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

// coverage returns the status of each wanted track, keyed by language (forced tracks get a "+forced" suffix).
func (h *harness) coverage(file domain.MediaFileID) map[string]domain.CoverageStatus {
	h.t.Helper()
	out := map[string]domain.CoverageStatus{}
	for _, c := range h.view(file).Wanted {
		key := string(c.Language)
		if c.Forced {
			key += "+forced"
		}
		out[key] = c.Status.Coverage()
	}
	return out
}

// searched lists the files of the search jobs, in order.
func (h *harness) searched() []domain.MediaFileID {
	files := []domain.MediaFileID{}
	for _, job := range h.app.Jobs[services.SearchFile]() {
		files = append(files, job.MediaFile)
	}
	return files
}

func (h *harness) agentJobs() []events.RunAgentJob {
	h.t.Helper()
	return h.app.Events[events.RunAgentJob]()
}

func (h *harness) wanted(file domain.MediaFileID, language domain.Language) domain.WantedStatus {
	h.t.Helper()
	for _, row := range h.view(file).Wanted {
		if row.Language == language && !row.Forced {
			return row.Status
		}
	}
	h.t.Fatalf("no wanted row for %s", language)
	return ""
}

// whisperDone delivers WhisperCompleted for a subtitle staged at stagedSubtitle.
func (h *harness) whisperDone(file domain.MediaFileID, job domain.JobID) {
	h.t.Helper()
	h.app.Deliver(h.t, events.WhisperCompleted{
		Job: job, MediaFile: file, Language: english, StagedPath: stagedSubtitle,
	})
}

func (h *harness) whisperFailed(file domain.MediaFileID, final bool) {
	h.t.Helper()
	h.app.Deliver(h.t, events.JobFailed{
		Job: domain.NewID[domain.JobID](), Kind: domain.JobKindWhisper, MediaFile: file, Reason: "no", Final: final, Language: english,
	})
}
