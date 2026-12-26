package flows_test

import (
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"magpie/internal/acquisition"
	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity"
	activityapi "magpie/internal/activity/api"
	"magpie/internal/catalog"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/library"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/requests"
	requestsapi "magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"

	"github.com/bwees/gusset/gussettest"
)

const (
	availableTmdb    = domain.TmdbID(1001)
	availableName    = "Available Flow"
	availableRelease = "Available.Flow.2024.1080p.WEB-DL.DDP5.1.H.264-GRP"
)

// flowOneEvents are flow 1's events after the approval, in the order they happen.
var flowOneEvents = []string{
	requestsapi.TypeRequestApproved,
	catalogapi.TypeTitleAdded,
	acquisitionapi.TypeSearchStarted,
	acquisitionapi.TypeReleaseGrabbed,
	acquisitionapi.TypeDownloadCompleted,
	libraryapi.TypeFileImported,
	libraryapi.TypeItemAvailable,
	requestsapi.TypeRequestAvailable,
}

// englishSubbedMovie carries English subtitles inside the file, so Subtitles settles without a provider.
func englishSubbedMovie() libraryapi.MediaInfo {
	info := h264Movie()
	info.Streams = append(info.Streams, libraryapi.Stream{Index: len(info.Streams), Kind: libraryapi.StreamSubtitle, Codec: "subrip", Language: english})
	return info
}

// Flow 1: alice's approved request is added, searched, grabbed, downloaded and imported; the import makes
// the request AVAILABLE and alice hears about it. The admin's live socket sees every step.
func TestRequestedMovieBecomesAvailable(t *testing.T) {
	f := newRequestFlow(t)
	f.movieOnTMDB(availableTmdb, availableName, movieYear)
	item := f.release(availableRelease, releaseSeeders)
	f.answer(item)
	socket := openLive(f.admin)

	pending := f.request(f.alice, availableTmdb)
	f.approve(pending.ID)
	title := f.titleAdded(availableTmdb)
	imported := f.download(item, englishSubbedMovie())

	available := func() []string { return f.availableProblems(pending.ID, title, imported) }
	f.settles("the available request", available)
	f.assertLiveInOrder(socket)

	f.repeat[catalog.AddTitle]()
	f.repeat[acquisition.SettleSearch]()
	f.repeat[acquisition.CheckDownload]()
	f.repeat[library.ImportDownload]()
	f.settles("the available request after its jobs ran again", available)
}

func (f *requestFlow) availableProblems(request domain.RequestID, title domain.TitleID, imported libraryapi.FileImported) []string {
	f.t.Helper()
	var problems []string
	if got := f.alice.Get[requests.RequestResponse](requestsPath+"/"+string(request), nil); got.Status != requestsapi.StatusAvailable {
		problems = append(problems, fmt.Sprintf("request = %+v, want AVAILABLE", got))
	}
	list := f.alice.Get[activity.NotificationListResponse](notificationsPath, nil)
	available := slices.DeleteFunc(list.Notifications, func(n activity.NotificationResponse) bool { return n.Kind != activityapi.KindRequestAvailable })
	if len(available) != 1 {
		problems = append(problems, fmt.Sprintf("alice's notifications = %+v, want one REQUEST_AVAILABLE", list.Notifications))
	}

	rows := f.admin.Get[[]activity.PipelineRowResponse](pipelinePath+titleQuery+string(title), nil)
	if len(rows) != 1 || rows[0].Stage != activityapi.StageAvailable || rows[0].Subs == nil || rows[0].Subs.State != activityapi.SubsSettled {
		problems = append(problems, fmt.Sprintf("pipeline = %+v, want one AVAILABLE row with subtitles settled", rows))
	}
	if !exists(imported.Path) || imported.Origin != domain.OriginDownload {
		problems = append(problems, fmt.Sprintf("imported %+v, on disk %v", imported, exists(imported.Path)))
	}
	if !slices.Contains(f.jellyfin.Refreshed(), filepath.Dir(imported.Path)) {
		problems = append(problems, fmt.Sprintf("Jellyfin refreshed %v, want the title's folder", f.jellyfin.Refreshed()))
	}
	for _, eventType := range flowOneEvents {
		if got := f.ofType(eventType); len(got) != 1 {
			problems = append(problems, fmt.Sprintf("%s published %d times, want once", eventType, len(got)))
		}
	}
	settled := f.published(func(e subtitlesapi.CoverageSettled) bool { return e.MediaFile == imported.MediaFile })
	cutoff := f.published(func(e acquisitionapi.CutoffMet) bool {
		return e.File == imported.MediaFile && e.Origin == domain.OriginDownload
	})
	if len(settled) != 1 || !slices.Equal(settled[0].Satisfied, []domain.Language{english}) || len(cutoff) != 1 {
		problems = append(problems, fmt.Sprintf("coverage settled %+v, cutoff met %+v; want each once", settled, cutoff))
	}
	return problems
}

func (h *harness) ofType(eventType string) []domain.Message {
	return h.published(func(m domain.Message) bool { return m.Type() == eventType })
}

// assertLiveInOrder checks that the flow events happened in order, and that the socket got each one once, with
// its payload.
func (f *requestFlow) assertLiveInOrder(socket *gussettest.Live) {
	f.t.Helper()
	all := f.Events[domain.Message]()
	positions := make([]int, 0, len(flowOneEvents))
	for _, eventType := range flowOneEvents {
		onSocket, stored := socket.Events[any](eventType), f.ofType(eventType)
		if len(onSocket) != 1 || len(stored) != 1 || !reflect.DeepEqual(onSocket[0], asJSON(f.t, stored[0])) {
			f.t.Errorf("%s: live %+v, published %+v; want the same one", eventType, onSocket, stored)
		}
		positions = append(positions, slices.IndexFunc(all, func(m domain.Message) bool { return m.Type() == eventType }))
	}
	if !slices.IsSorted(positions) {
		f.t.Errorf("flow events were published at positions %v, want flow order", positions)
	}
}

// asJSON is v as a client reads it.
func asJSON(t *testing.T, v any) (out any) {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
