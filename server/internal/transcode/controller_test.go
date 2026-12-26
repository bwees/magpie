package transcode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/apptest"
	"magpie/internal/transcode/api"
)

func (f *fixture) do(user domain.Principal, method, path string, in any) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.app.As(user).Do(method, "/api"+path, in)
}

// The bounds in the tags of the requests.
const (
	maxTransferCap   = 16
	maxSlotsPerGPU   = 4
	maxSlotsOverride = 8
	minLowBitratePct = 10
	maxLowBitratePct = 100
	maxSavingPct     = 90
)

var (
	admin     = domain.Principal{User: "admin", Admin: true}
	requester = domain.Principal{User: "requester"}
)

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return v
}

func TestAgentEndpointsAreAdminOnly(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/transcode/agents", "/transcode/secret", "/transcode/settings", "/transcode/backlog", "/transcode/exclusions"} {
		if rec := f.do(requester, http.MethodGet, path, nil); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s as requester = %d, want 403", path, rec.Code)
		}
	}
}

func TestListAgentsShowsEffectiveSlots(t *testing.T) {
	f := newFixture(t)
	id := domain.NewID[domain.AgentID]()
	f.connect(testHello(id))

	rec := f.do(admin, http.MethodGet, "/transcode/agents", nil)

	agents := decodeJSON[[]AgentResponse](t, rec)
	if rec.Code != http.StatusOK || len(agents) != 1 {
		t.Fatalf("status %d, agents %+v", rec.Code, agents)
	}
	got := agents[0]
	if got.ID != string(id) || !got.Online || got.SlotsOverride != nil || got.Devices[0].Slots != defaultSlotsPerGPU {
		t.Fatalf("agent = %+v", got)
	}
}

func TestAgentResponseHasUsableSlotsAndEachGPUsLimit(t *testing.T) {
	agent, two := mixedAgent()

	got := agentResponse(agent, testDefault)

	limits := []int{got.Devices[0].Slots, got.Devices[1].Slots, got.Devices[2].Slots}
	if want := []int{1, two, two}; !slices.Equal(limits, want) || got.UsableSlots != 1+two {
		t.Fatalf("per-GPU limits %v (want %v), usable %d (want %d)", limits, want, got.UsableSlots, 1+two)
	}
}

// touchUnseen moves the jobs not yet listed to the newest update time, as progress or a retry does.
func (f *fixture) touchUnseen(seen []string) {
	f.t.Helper()
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		q := f.db.Conn(ctx).Model(&jobRow{})
		if len(seen) > 0 {
			q = q.Where("id NOT IN ?", seen)
		}
		return q.Update("updated_at", f.app.Now().Add(time.Hour)).Error
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestJobListPagesTheQueueInAStableOrder(t *testing.T) {
	const queued = 5
	const pageSize = 2
	f := newFixture(t)
	for i := range queued {
		f.cutoff(f.addFile(h264Movie(int64(i))), domain.OriginLibraryScan)
	}

	var seen []string
	for offset := 0; offset < queued; offset += pageSize {
		path := fmt.Sprintf("/transcode/jobs?state=QUEUED&limit=%d&offset=%d", pageSize, offset)
		list := decodeJSON[JobListResponse](t, f.do(admin, http.MethodGet, path, nil))
		if list.Total != queued {
			t.Fatalf("offset %d: total = %d, want %d", offset, list.Total, queued)
		}
		for _, job := range list.Jobs {
			seen = append(seen, job.ID)
		}
		f.touchUnseen(seen)
	}
	slices.Sort(seen)
	if distinct := slices.Compact(seen); len(distinct) != queued {
		t.Fatalf("pages reached %d distinct jobs, want %d", len(distinct), queued)
	}
	if rec := f.do(admin, http.MethodGet, "/transcode/jobs?offset=-1", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("negative offset = %d, want 422", rec.Code)
	}
}

func TestUpdateAgentValidatesAndFindsTheAgent(t *testing.T) {
	f := newFixture(t)
	id := domain.NewID[domain.AgentID]()
	f.connect(testHello(id))
	tooMany := maxSlotsOverride + 1
	two := 2

	if rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", UpdateAgentRequest{AgentByID: AgentByID{ID: id}, SlotsOverride: &tooMany, Mode: api.TransferDownloadFirst}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("slots %d = %d, want 422", tooMany, rec.Code)
	}
	if rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", UpdateAgentRequest{AgentByID: AgentByID{ID: domain.NewID[domain.AgentID]()}, Mode: api.TransferDownloadFirst}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown agent = %d, want 404", rec.Code)
	}

	rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", UpdateAgentRequest{AgentByID: AgentByID{ID: id}, SlotsOverride: &two, Mode: api.TransferDirectRead})
	got := decodeJSON[AgentResponse](t, rec)
	if rec.Code != http.StatusOK || got.Mode != api.TransferDirectRead || got.Devices[0].Slots != two {
		t.Fatalf("status %d, agent %+v", rec.Code, got)
	}
}

func TestRetestOfADisconnectedAgentConflicts(t *testing.T) {
	f := newFixture(t)

	if rec := f.do(admin, http.MethodPost, "/transcode/agents/"+string(domain.NewID[domain.AgentID]())+"/retest", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retest = %d, want 409", rec.Code)
	}
}

func TestSecretIsMasked(t *testing.T) {
	rec := newFixture(t).do(admin, http.MethodGet, "/transcode/secret", nil)

	got := decodeJSON[AgentSecretResponse](t, rec)
	if !got.Configured || got.Secret != apptest.AgentSecret || strings.Contains(got.Masked, apptest.AgentSecret[:maskLength]) ||
		!strings.HasSuffix(got.Masked, apptest.AgentSecret[len(apptest.AgentSecret)-maskVisibleTail:]) {
		t.Fatalf("secret = %+v", got)
	}
}

func TestSettingsRoundTripWithinBounds(t *testing.T) {
	f := newFixture(t)

	defaults := decodeJSON[TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil))
	if defaults.TransferCap != defaultTransferCap || defaults.DefaultSlotsPerGPU != defaultSlotsPerGPU ||
		!defaults.Enabled || defaults.TargetCodec != api.TargetHEVC10 || defaults.Preset != api.PresetHigh ||
		defaults.BitrateCapsMbps[api.Resolution1080] != defaultCap1080Mbps || defaults.LowBitratePct != defaultLowBitratePct ||
		defaults.MinSavingPct != defaultMinSavingPct || !defaults.SkipAlreadyTarget || !defaults.SkipLowBitrate ||
		len(defaults.Encoders) != len(calibration.Encoders) {
		t.Fatalf("defaults = %+v", defaults)
	}

	valid := func() UpdateTranscodeSettingsRequest {
		return UpdateTranscodeSettingsRequest{
			Enabled: true, TargetCodec: api.TargetAV110, Preset: api.PresetSmall,
			BitrateCapsMbps: map[api.ResolutionClass]int{
				api.Resolution2160: MaxCapMbps, api.Resolution1080: 8, api.Resolution720: 4, api.ResolutionSD: MinCapMbps,
			},
			SkipLowBitrate: true, LowBitratePct: maxLowBitratePct, MinSavingPct: 0,
			EncoderOverrides: map[string]int{EncoderAV1NVENC: 30},
			TransferCap:      maxTransferCap, DefaultSlotsPerGPU: maxSlotsPerGPU,
		}
	}
	outOfRange := map[string]func(*UpdateTranscodeSettingsRequest){
		"transfer cap": func(r *UpdateTranscodeSettingsRequest) { r.TransferCap = maxTransferCap + 1 },
		"bitrate cap":  func(r *UpdateTranscodeSettingsRequest) { r.BitrateCapsMbps[api.Resolution720] = MaxCapMbps + 1 },
		"missing cap":  func(r *UpdateTranscodeSettingsRequest) { delete(r.BitrateCapsMbps, api.ResolutionSD) },
		"low bitrate":  func(r *UpdateTranscodeSettingsRequest) { r.LowBitratePct = minLowBitratePct - 1 },
		"saving":       func(r *UpdateTranscodeSettingsRequest) { r.MinSavingPct = maxSavingPct + 1 },
		"target":       func(r *UpdateTranscodeSettingsRequest) { r.TargetCodec = "H264" },
		"preset":       func(r *UpdateTranscodeSettingsRequest) { r.Preset = "ULTRA" },
		"override range": func(r *UpdateTranscodeSettingsRequest) {
			r.EncoderOverrides[EncoderSVTAV1] = calibration.Encoders[EncoderSVTAV1].Quality.Max + 1
		},
		"override encoder": func(r *UpdateTranscodeSettingsRequest) { r.EncoderOverrides["h264_nvenc"] = 20 },
	}
	for name, change := range outOfRange {
		body := valid()
		change(&body)
		if rec := f.do(admin, http.MethodPut, "/transcode/settings", body); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s = %d, want 422", name, rec.Code)
		}
	}
	if got := decodeJSON[TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil)); got.TransferCap != defaultTransferCap {
		t.Fatalf("a refused update stored the transfer cap %d", got.TransferCap)
	}

	updated := valid()
	if rec := f.do(admin, http.MethodPut, "/transcode/settings", updated); rec.Code != http.StatusOK {
		t.Fatalf("update = %d: %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil))
	if got.TransferCap != maxTransferCap || got.DefaultSlotsPerGPU != maxSlotsPerGPU || got.TargetCodec != api.TargetAV110 ||
		got.Preset != api.PresetSmall || got.BitrateCapsMbps[api.Resolution2160] != MaxCapMbps || got.SkipAlreadyTarget ||
		got.LowBitratePct != maxLowBitratePct || got.EncoderOverrides[EncoderAV1NVENC] != 30 {
		t.Fatalf("settings = %+v, want %+v", got, updated)
	}
}

func TestJobEndpointsListCancelAndRetry(t *testing.T) {
	f := newFixture(t)
	queued := f.addFile(h264Movie(0))
	f.cutoff(queued, domain.OriginLibraryScan)
	job := f.onlyJob(queued)

	if rec := f.do(requester, http.MethodGet, "/transcode/jobs", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("requester list = %d, want 403", rec.Code)
	}
	list := decodeJSON[JobListResponse](t, f.do(admin, http.MethodGet, "/transcode/jobs?state=QUEUED", nil))
	if len(list.Jobs) != 1 || list.Backlog != 1 || list.Counts[api.StateQueued] != 1 {
		t.Fatalf("list = %+v", list)
	}
	if got := list.Jobs[0]; got.ID != string(job.ID) || got.TitleName != "Movie" || got.TargetCodec != api.TargetHEVC10 || got.MaxAttempts != MaxAttempts {
		t.Fatalf("job = %+v", got)
	}
	if rec := f.do(admin, http.MethodGet, "/transcode/jobs?state=NOPE", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown state = %d, want 422", rec.Code)
	}

	if rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(job.ID)+"/retry", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retry of a queued job = %d, want 409", rec.Code)
	}
	rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(job.ID)+"/cancel", nil)
	if got := decodeJSON[JobResponse](t, rec); rec.Code != http.StatusOK || got.State != api.StateCancelled {
		t.Fatalf("cancel = %d %+v", rec.Code, got)
	}
	if rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(job.ID)+"/cancel", nil); rec.Code != http.StatusConflict {
		t.Fatalf("second cancel = %d, want 409", rec.Code)
	}
	if rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(domain.NewID[domain.JobID]())+"/cancel", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown job = %d, want 404", rec.Code)
	}
}

func TestJobEndpointDismissesOnlyFailedJobs(t *testing.T) {
	f := newFixture(t)
	queued := f.addFile(h264Movie(0))
	f.cutoff(queued, domain.OriginLibraryScan)
	job := f.onlyJob(queued)
	path := "/transcode/jobs/" + string(job.ID)

	if rec := f.do(admin, http.MethodDelete, path, nil); rec.Code != http.StatusConflict {
		t.Fatalf("dismiss of a queued job = %d, want 409", rec.Code)
	}
	err := f.db.Write(context.Background(), func(ctx context.Context) error {
		return f.db.Conn(ctx).Model(&jobRow{}).Where("id = ?", job.ID).Update("state", api.StateFailed).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.do(requester, http.MethodDelete, path, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("requester dismiss = %d, want 403", rec.Code)
	}
	if rec := f.do(admin, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := jobIn(f.db.Conn(context.Background()), job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("after dismiss err = %v, want ErrJobNotFound", err)
	}
	if rec := f.do(admin, http.MethodDelete, path, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("second dismiss = %d, want 404", rec.Code)
	}
}

func TestExclusionEndpointsExcludeAndInclude(t *testing.T) {
	f := newFixture(t)
	file := f.addFile(h264Movie(0))
	f.cutoff(file, domain.OriginLibraryScan)
	path := "/transcode/exclusions/TITLE/" + string(file.Title)

	if rec := f.do(requester, http.MethodPut, path, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("requester exclude = %d, want 403", rec.Code)
	}
	if rec := f.do(admin, http.MethodPut, "/transcode/exclusions/SHELF/x", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown scope = %d, want 422", rec.Code)
	}
	if rec := f.do(admin, http.MethodPut, path, nil); rec.Code != http.StatusOK {
		t.Fatalf("exclude = %d: %s", rec.Code, rec.Body.String())
	}
	listed := decodeJSON[[]ExclusionResponse](t, f.do(admin, http.MethodGet, "/transcode/exclusions", nil))
	if len(listed) != 1 || listed[0].Scope != ExcludeTitle || listed[0].Ref != string(file.Title) {
		t.Fatalf("exclusions = %+v", listed)
	}
	backlog := decodeJSON[BacklogResponse](t, f.do(admin, http.MethodGet, "/transcode/backlog", nil))
	if backlog.Backlog != 0 || backlog.Eligible != 1 || backlog.Skipped[api.SkipExcluded] != 1 {
		t.Fatalf("backlog = %+v, want one excluded file", backlog)
	}

	if rec := f.do(admin, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("include = %d: %s", rec.Code, rec.Body.String())
	}
	backlog = decodeJSON[BacklogResponse](t, f.do(admin, http.MethodGet, "/transcode/backlog", nil))
	if backlog.Backlog != 1 || len(backlog.Skipped) != 0 {
		t.Fatalf("backlog = %+v, want the file queued again", backlog)
	}
}

func TestSweepEndpointRunsInTheBackground(t *testing.T) {
	f := newFixture(t)

	if rec := f.do(admin, http.MethodPost, "/transcode/backlog/sweep", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("sweep = %d: %s", rec.Code, rec.Body.String())
	}
	if jobs := f.app.Jobs[SweepBacklog](); !slices.Equal(jobs, []SweepBacklog{{}}) {
		t.Fatalf("jobs = %+v, want one sweep", jobs)
	}
}
