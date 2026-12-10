package activity

import (
	"context"
	"testing"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	requestsapi "magpie/internal/requests/api"
)

var admin = domain.Principal{User: domain.UserID("admin"), Admin: true}

// wantedSeries adds a monitored series to the catalog fake. Each episode is wanted unless wanted says otherwise.
func (h *harness) wantedSeries(numbering ...[2]int) (domain.TitleID, []domain.EpisodeID) {
	h.t.Helper()
	title, episodes := h.series(numbering...)
	h.catalog.PutTitle(catalogapi.Title{ID: title, Kind: domain.MediaKindSeries, Name: seriesName, Monitored: true, Released: true})
	for i, episode := range episodes {
		h.setEpisode(title, episode, numbering[i], true, true)
	}
	return title, episodes
}

func (h *harness) setEpisode(title domain.TitleID, episode domain.EpisodeID, n [2]int, monitored, released bool) {
	h.catalog.PutEpisode(catalogapi.Episode{ID: episode, Title: title, Season: n[0], Number: n[1], Monitored: monitored, Released: released})
}

func episodeRef(episode domain.EpisodeID, n [2]int) []domain.EpisodeRef {
	return []domain.EpisodeRef{{Episode: episode, Season: n[0], Number: n[1]}}
}

// HA12: an episode Catalog does not want (here: monitored, not yet released) must not lead the Title stage.
func TestTitleStageCountsOnlyCatalogWantedEpisodes(t *testing.T) {
	h := newHarness(t)
	first, second := [2]int{1, 1}, [2]int{1, 2}
	title, episodes := h.wantedSeries(first, second)
	h.setEpisode(title, episodes[1], second, true, false)
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(libraryapi.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Episodes: episodeRef(episodes[0], first)})
	h.deliver(libraryapi.ItemAvailable{Title: title, Episodes: episodes[:1]})

	stages, err := h.service.TitleStages(context.Background(), admin, []domain.TitleID{title})
	if err != nil {
		t.Fatal(err)
	}
	if got := stages[title]; got.Stage != api.StageAvailable {
		t.Errorf("title stage = %s, want AVAILABLE: the unreleased episode is not wanted", got.Stage)
	}

	rows, err := h.service.Pipeline(context.Background(), admin, title)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(episodes) || !rows[0].Wanted || rows[1].Wanted {
		t.Errorf("rows wanted = %+v, want only the released episode wanted", rows)
	}
}

// HA12: a row whose episode Catalog stopped monitoring is not wanted, even before the projection hears of it.
func TestUnmonitoredEpisodeRowIsNotWanted(t *testing.T) {
	h := newHarness(t)
	first, second := [2]int{1, 1}, [2]int{1, 2}
	title, episodes := h.wantedSeries(first, second)
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(libraryapi.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Episodes: episodeRef(episodes[0], first)})
	h.deliver(libraryapi.ItemAvailable{Title: title, Episodes: episodes[:1]})
	h.setEpisode(title, episodes[1], second, false, true)

	stages, err := h.service.TitleStages(context.Background(), admin, []domain.TitleID{title})
	if err != nil {
		t.Fatal(err)
	}
	if got := stages[title]; got.Stage != api.StageAvailable || got.Episode == nil || *got.Episode != episodes[0] {
		t.Errorf("title stage = %+v, want the wanted episode's AVAILABLE row", got)
	}
}

// LV2: a file found by a library scan never ran the download step, so the step is skipped, not done.
func TestScannedFileSkipsTheDownloadStep(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(libraryapi.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Origin: domain.OriginLibraryScan})

	steps := h.row(title).Steps
	if steps.Download.State != api.StepSkipped || steps.Download.At != nil {
		t.Errorf("download step = %+v, want SKIPPED with no time", steps.Download)
	}
	if steps.Import.State != api.StepDone || steps.Import.At == nil {
		t.Errorf("import step = %+v, want DONE with a time", steps.Import)
	}
	if steps.Transcode.State != api.StepNone {
		t.Errorf("transcode step = %+v, want NONE: it never ran", steps.Transcode)
	}
}

// LV2: a downloaded file records each step that ran, with the release.
func TestDownloadedFileRecordsItsSteps(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	movieWithFile(h, title)

	steps := h.row(title).Steps
	if steps.Download.State != api.StepDone || steps.Download.At == nil || steps.Download.Release != releaseName {
		t.Errorf("download step = %+v, want DONE with a time and the release", steps.Download)
	}
	if steps.Import.State != api.StepDone || steps.Subtitles.State != api.StepRunning {
		t.Errorf("steps = %+v, want import DONE and subtitles RUNNING", steps)
	}
}

// HA02: a request's stage covers only the seasons it asked for.
func TestRequestStageCoversOnlyTheRequestedSeasons(t *testing.T) {
	h := newHarness(t)
	first, second := [2]int{1, 1}, [2]int{2, 1}
	title, episodes := h.wantedSeries(first, second)
	h.deliver(titleAdded(title, domain.MediaKindSeries, episodes...))
	h.deliver(acquisitionapi.ReleaseGrabbed{Download: domain.NewID[domain.DownloadID](), Title: title, Episodes: episodes[1:], Release: releaseName})

	requester := domain.Principal{User: domain.UserID("requester")}
	request := requestsapi.Request{
		ID: domain.NewID[domain.RequestID](), User: requester.User, Kind: domain.MediaKindSeries, Title: &title,
		Scope: requestsapi.ScopeSeasons, Seasons: []int{second[0]}, Status: requestsapi.StatusProcessing,
	}
	h.requests.PutRequest(request)

	stages, err := h.service.RequestStages(context.Background(), requester, []domain.RequestID{request.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := stages[request.ID]; !ok || got.Stage != api.StageDownloading {
		t.Errorf("request stage = %+v, want DOWNLOADING for season 2", got)
	}

	stranger := domain.Principal{User: domain.UserID("stranger")}
	hidden, err := h.service.RequestStages(context.Background(), stranger, []domain.RequestID{request.ID})
	if err != nil || len(hidden) != 0 {
		t.Errorf("stranger's stages = %v, %v; want none", hidden, err)
	}
}
