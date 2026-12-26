package activity_test

import (
	"context"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
)

var admin = domain.Principal{User: domain.UserID("admin"), Admin: true}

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
	h.deliver(events.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Episodes: episodeRef(episodes[0], first)})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes[:1]})

	stages, err := h.service.TitleStages(context.Background(), admin, []domain.TitleID{title})
	if err != nil {
		t.Fatal(err)
	}
	if got := stages[title]; got.Stage != domain.StageAvailable {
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
	h.deliver(events.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Episodes: episodeRef(episodes[0], first)})
	h.deliver(events.ItemAvailable{Title: title, Episodes: episodes[:1]})
	h.setEpisode(title, episodes[1], second, false, true)

	stages, err := h.service.TitleStages(context.Background(), admin, []domain.TitleID{title})
	if err != nil {
		t.Fatal(err)
	}
	if got := stages[title]; got.Stage != domain.StageAvailable || got.Episode == nil || *got.Episode != episodes[0] {
		t.Errorf("title stage = %+v, want the wanted episode's AVAILABLE row", got)
	}
}

// LV2: a file found by a library scan never ran the download step, so the step is skipped, not done.
func TestScannedFileSkipsTheDownloadStep(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	h.deliver(titleAdded(title, domain.MediaKindMovie))
	h.deliver(events.FileImported{MediaFile: domain.NewID[domain.MediaFileID](), Title: title, Origin: domain.OriginLibraryScan})

	steps := h.row(title).Steps
	if steps.Download.State != domain.StepSkipped || steps.Download.At != nil {
		t.Errorf("download step = %+v, want SKIPPED with no time", steps.Download)
	}
	if steps.Import.State != domain.StepDone || steps.Import.At == nil {
		t.Errorf("import step = %+v, want DONE with a time", steps.Import)
	}
	if steps.Transcode.State != domain.StepNone {
		t.Errorf("transcode step = %+v, want NONE: it never ran", steps.Transcode)
	}
}

// LV2: a downloaded file records each step that ran, with the release.
func TestDownloadedFileRecordsItsSteps(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	movieWithFile(h, title)

	steps := h.row(title).Steps
	if steps.Download.State != domain.StepDone || steps.Download.At == nil || steps.Download.Release != releaseName {
		t.Errorf("download step = %+v, want DONE with a time and the release", steps.Download)
	}
	if steps.Import.State != domain.StepDone || steps.Subtitles.State != domain.StepRunning {
		t.Errorf("steps = %+v, want import DONE and subtitles RUNNING", steps)
	}
}
