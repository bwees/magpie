package transcode_test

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

	"magpie/internal/apptest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/services"
)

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

	agents := decodeJSON[[]dtos.AgentResponse](t, rec)
	if rec.Code != http.StatusOK || len(agents) != 1 {
		t.Fatalf("status %d, agents %+v", rec.Code, agents)
	}
	got := agents[0]
	if got.ID != string(id) || !got.Online || got.SlotsOverride != nil || got.Devices[0].Slots != services.DefaultSlotsPerGPU {
		t.Fatalf("agent = %+v", got)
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
		list := decodeJSON[dtos.JobListResponse](t, f.do(admin, http.MethodGet, path, nil))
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

	if rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", dtos.UpdateAgentRequest{AgentByID: dtos.AgentByID{ID: id}, SlotsOverride: &tooMany, Mode: domain.TransferDownloadFirst}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("slots %d = %d, want 422", tooMany, rec.Code)
	}
	if rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", dtos.UpdateAgentRequest{AgentByID: dtos.AgentByID{ID: domain.NewID[domain.AgentID]()}, Mode: domain.TransferDownloadFirst}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown agent = %d, want 404", rec.Code)
	}

	rec := f.do(admin, http.MethodPatch, "/transcode/agents/{id}", dtos.UpdateAgentRequest{AgentByID: dtos.AgentByID{ID: id}, SlotsOverride: &two, Mode: domain.TransferDirectRead})
	got := decodeJSON[dtos.AgentResponse](t, rec)
	if rec.Code != http.StatusOK || got.Mode != domain.TransferDirectRead || got.Devices[0].Slots != two {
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

	got := decodeJSON[dtos.AgentSecretResponse](t, rec)
	if !got.Configured || got.Secret != apptest.AgentSecret || strings.Contains(got.Masked, apptest.AgentSecret[:services.MaskLength]) ||
		!strings.HasSuffix(got.Masked, apptest.AgentSecret[len(apptest.AgentSecret)-services.MaskVisibleTail:]) {
		t.Fatalf("secret = %+v", got)
	}
}

func TestSettingsRoundTripWithinBounds(t *testing.T) {
	f := newFixture(t)

	defaults := decodeJSON[dtos.TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil))
	if defaults.TransferCap != services.DefaultTransferCap || defaults.DefaultSlotsPerGPU != services.DefaultSlotsPerGPU ||
		!defaults.Enabled || defaults.TargetCodec != domain.TargetHEVC10 || defaults.Preset != domain.PresetHigh ||
		defaults.BitrateCapsMbps[domain.Resolution1080] != domain.DefaultCap1080Mbps || defaults.LowBitratePct != domain.DefaultLowBitratePct ||
		defaults.MinSavingPct != domain.DefaultMinSavingPct || !defaults.SkipAlreadyTarget || !defaults.SkipLowBitrate ||
		len(defaults.Encoders) != len(domain.Calibration.Encoders) {
		t.Fatalf("defaults = %+v", defaults)
	}

	valid := func() dtos.UpdateTranscodeSettingsRequest {
		return dtos.UpdateTranscodeSettingsRequest{
			Enabled: true, TargetCodec: domain.TargetAV110, Preset: domain.PresetSmall,
			BitrateCapsMbps: map[domain.ResolutionClass]int{
				domain.Resolution2160: domain.MaxCapMbps, domain.Resolution1080: 8, domain.Resolution720: 4, domain.ResolutionSD: domain.MinCapMbps,
			},
			SkipLowBitrate: true, LowBitratePct: maxLowBitratePct, MinSavingPct: 0,
			EncoderOverrides: map[string]int{services.EncoderAV1NVENC: 30},
			TransferCap:      maxTransferCap, DefaultSlotsPerGPU: maxSlotsPerGPU,
		}
	}
	outOfRange := map[string]func(*dtos.UpdateTranscodeSettingsRequest){
		"transfer cap": func(r *dtos.UpdateTranscodeSettingsRequest) { r.TransferCap = maxTransferCap + 1 },
		"bitrate cap": func(r *dtos.UpdateTranscodeSettingsRequest) {
			r.BitrateCapsMbps[domain.Resolution720] = domain.MaxCapMbps + 1
		},
		"missing cap": func(r *dtos.UpdateTranscodeSettingsRequest) { delete(r.BitrateCapsMbps, domain.ResolutionSD) },
		"low bitrate": func(r *dtos.UpdateTranscodeSettingsRequest) { r.LowBitratePct = minLowBitratePct - 1 },
		"saving":      func(r *dtos.UpdateTranscodeSettingsRequest) { r.MinSavingPct = maxSavingPct + 1 },
		"target":      func(r *dtos.UpdateTranscodeSettingsRequest) { r.TargetCodec = "H264" },
		"preset":      func(r *dtos.UpdateTranscodeSettingsRequest) { r.Preset = "ULTRA" },
		"override range": func(r *dtos.UpdateTranscodeSettingsRequest) {
			r.EncoderOverrides[services.EncoderSVTAV1] = domain.Calibration.Encoders[services.EncoderSVTAV1].Quality.Max + 1
		},
		"override encoder": func(r *dtos.UpdateTranscodeSettingsRequest) { r.EncoderOverrides["h264_nvenc"] = 20 },
	}
	for name, change := range outOfRange {
		body := valid()
		change(&body)
		if rec := f.do(admin, http.MethodPut, "/transcode/settings", body); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s = %d, want 422", name, rec.Code)
		}
	}
	if got := decodeJSON[dtos.TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil)); got.TransferCap != services.DefaultTransferCap {
		t.Fatalf("a refused update stored the transfer cap %d", got.TransferCap)
	}

	updated := valid()
	if rec := f.do(admin, http.MethodPut, "/transcode/settings", updated); rec.Code != http.StatusOK {
		t.Fatalf("update = %d: %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[dtos.TranscodeSettingsResponse](t, f.do(admin, http.MethodGet, "/transcode/settings", nil))
	if got.TransferCap != maxTransferCap || got.DefaultSlotsPerGPU != maxSlotsPerGPU || got.TargetCodec != domain.TargetAV110 ||
		got.Preset != domain.PresetSmall || got.BitrateCapsMbps[domain.Resolution2160] != domain.MaxCapMbps || got.SkipAlreadyTarget ||
		got.LowBitratePct != maxLowBitratePct || got.EncoderOverrides[services.EncoderAV1NVENC] != 30 {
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
	list := decodeJSON[dtos.JobListResponse](t, f.do(admin, http.MethodGet, "/transcode/jobs?state=QUEUED", nil))
	if len(list.Jobs) != 1 || list.Backlog != 1 || list.Counts[domain.JobStateQueued] != 1 {
		t.Fatalf("list = %+v", list)
	}
	if got := list.Jobs[0]; got.ID != string(job.ID) || got.TitleName != "Movie" || got.TargetCodec != domain.TargetHEVC10 || got.MaxAttempts != services.MaxAttempts {
		t.Fatalf("job = %+v", got)
	}
	if rec := f.do(admin, http.MethodGet, "/transcode/jobs?state=NOPE", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown state = %d, want 422", rec.Code)
	}

	if rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(job.ID)+"/retry", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retry of a queued job = %d, want 409", rec.Code)
	}
	rec := f.do(admin, http.MethodPost, "/transcode/jobs/"+string(job.ID)+"/cancel", nil)
	if got := decodeJSON[dtos.JobResponse](t, rec); rec.Code != http.StatusOK || got.State != domain.JobStateCancelled {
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
		return f.db.Conn(ctx).Model(&models.JobRow{}).Where("id = ?", job.ID).Update("state", domain.JobStateFailed).Error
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
	if _, err := repositories.JobIn(f.db.Conn(context.Background()), job.ID); !errors.Is(err, repositories.ErrJobNotFound) {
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
	listed := decodeJSON[[]dtos.ExclusionResponse](t, f.do(admin, http.MethodGet, "/transcode/exclusions", nil))
	if len(listed) != 1 || listed[0].Scope != domain.ExcludeTitle || listed[0].Ref != string(file.Title) {
		t.Fatalf("exclusions = %+v", listed)
	}
	backlog := decodeJSON[dtos.BacklogResponse](t, f.do(admin, http.MethodGet, "/transcode/backlog", nil))
	if backlog.Backlog != 0 || backlog.Eligible != 1 || backlog.Skipped[domain.SkipExcluded] != 1 {
		t.Fatalf("backlog = %+v, want one excluded file", backlog)
	}

	if rec := f.do(admin, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("include = %d: %s", rec.Code, rec.Body.String())
	}
	backlog = decodeJSON[dtos.BacklogResponse](t, f.do(admin, http.MethodGet, "/transcode/backlog", nil))
	if backlog.Backlog != 1 || len(backlog.Skipped) != 0 {
		t.Fatalf("backlog = %+v, want the file queued again", backlog)
	}
}

func TestSweepEndpointRunsInTheBackground(t *testing.T) {
	f := newFixture(t)

	if rec := f.do(admin, http.MethodPost, "/transcode/backlog/sweep", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("sweep = %d: %s", rec.Code, rec.Body.String())
	}
	if jobs := f.app.Jobs[services.SweepBacklog](); !slices.Equal(jobs, []services.SweepBacklog{{}}) {
		t.Fatalf("jobs = %+v, want one sweep", jobs)
	}
}
