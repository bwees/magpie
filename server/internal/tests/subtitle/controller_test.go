package subtitle_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"

	"github.com/bwees/gusset/gussettest"
)

func call[T any](t *testing.T, client *gussettest.Client, method, path string, body any, wantStatus int) T {
	t.Helper()
	rec := client.Do(method, path, body)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, wantStatus)
	}
	var out T
	if rec.Body.Len() > 0 && wantStatus < http.StatusBadRequest {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestFileSubtitlesCandidatesAndDownloadOverHTTP(t *testing.T) {
	h := newHarness(t, english)
	h.setWhisper(false)
	file := h.episodeFile(spanishImage())
	h.imported(file)
	admin := h.as(true)
	base := "/api/subtitles/files/" + string(file.ID)

	got := call[dtos.FileSubtitlesResponse](t, admin, http.MethodGet, base, nil, http.StatusOK)
	if len(got.Subtitles) != 1 || got.Subtitles[0].Source != domain.SourceEmbedded || len(got.Coverage) != 1 ||
		got.Coverage[0].Status != domain.CoverageMissing || got.Coverage[0].Reason != events.MissingNoMatch {
		t.Fatalf("file = %+v, want the Spanish image track and English missing", got)
	}

	h.os.AddCandidates(h.episodeQuery(english), perfectEpisode(40, english))
	h.os.SetContent(40, srt)
	cands := call[[]dtos.CandidateResponse](t, admin, http.MethodGet, base+"/candidates?language=en", nil, http.StatusOK)
	if len(cands) != 1 || cands[0].Score != 100 || !cands[0].Acceptable || !cands[0].HashMatch {
		t.Fatalf("candidates = %+v, want one perfect match", cands)
	}
	got = call[dtos.FileSubtitlesResponse](t, admin, http.MethodPost, base+"/download",
		dtos.DownloadSubtitleRequest{FileID: 40, Language: english}, http.StatusOK)
	if got.Coverage[0].Status != domain.CoverageSatisfied || len(got.Subtitles) != 2 {
		t.Fatalf("after download = %+v, want English satisfied", got)
	}

	call[any](t, admin, http.MethodGet, base+"/candidates?language=klingon", nil, http.StatusUnprocessableEntity)
	call[any](t, admin, http.MethodGet, "/api/subtitles/files/"+string(domain.NewID[domain.MediaFileID]())+"/candidates?language=en", nil, http.StatusNotFound)
	call[any](t, h.as(false), http.MethodGet, base, nil, http.StatusForbidden)

	var embedded domain.SubtitleID
	for _, sub := range got.Subtitles {
		if sub.Source == domain.SourceEmbedded {
			embedded = sub.ID
		}
	}
	call[any](t, admin, http.MethodDelete, "/api/subtitles/"+string(embedded), nil, http.StatusConflict)
	call[any](t, admin, http.MethodDelete, "/api/subtitles/"+string(embedded)+"?block=maybe", nil, http.StatusUnprocessableEntity)
}

func TestOpenSubtitlesFailuresOverHTTP(t *testing.T) {
	h := newHarness(t, english)
	file := h.episodeFile(englishText())
	h.imported(file)
	h.os.AddCandidates(h.episodeQuery(english), perfectEpisode(41, english))
	admin := h.as(true)
	base := "/api/subtitles/files/" + string(file.ID)
	pick := dtos.DownloadSubtitleRequest{FileID: 41, Language: english}

	h.os.FailNext(fakes.OpenSubtitlesSearch, fmt.Errorf("%w: internal text", clients.ErrOpenSubtitlesUnavailable))
	if p := admin.Fails("opensubtitles_unavailable", http.MethodGet, base+"/candidates?language=en", nil); strings.Contains(p.Detail, "internal text") {
		t.Errorf("detail = %q, want no text of the adapter", p.Detail)
	}

	resetAt := h.app.Now().Add(quotaWait)
	h.seedQuota(0, resetAt)
	if p := admin.Fails("subtitle_quota_exhausted", http.MethodPost, base+"/download", pick); p.Status != http.StatusTooManyRequests || !strings.Contains(p.Detail, resetAt.Format(time.RFC3339)) {
		t.Errorf("problem = %+v, want 429 with the reset time", p)
	}

	h.app.Advance(quotaWait)
	h.os.FailAlways(fakes.OpenSubtitlesDownload, clients.ErrAuth)
	admin.Fails("opensubtitles_paused", http.MethodPost, base+"/download", pick)
}

func TestSettingsAndQuotaOverHTTP(t *testing.T) {
	h := newHarness(t, english)
	admin := h.as(true)

	cfg := call[dtos.SubtitleSettingsBody](t, admin, http.MethodGet, "/api/subtitles/settings", nil, http.StatusOK)
	want := dtos.SubtitleSettingsBody{
		WhisperEnabled: false, WhisperModel: "large-v3-turbo", AutoSync: true, MinScoreEpisode: 90, MinScoreMovie: 70,
		UpgradeWindowDays: 7, UpgradeCheckHours: 6,
	}
	if cfg != want {
		t.Fatalf("defaults = %+v, want %+v", cfg, want)
	}
	cfg.WhisperModel, cfg.MinScoreMovie, cfg.AutoSync = "medium", 80, false
	if saved := call[dtos.SubtitleSettingsBody](t, admin, http.MethodPut, "/api/subtitles/settings", cfg, http.StatusOK); saved != cfg {
		t.Errorf("saved = %+v, want %+v", saved, cfg)
	}
	bad := cfg
	bad.MinScoreEpisode = 101
	call[any](t, admin, http.MethodPut, "/api/subtitles/settings", bad, http.StatusUnprocessableEntity)
	bad = cfg
	bad.WhisperModel = "tiny"
	call[any](t, admin, http.MethodPut, "/api/subtitles/settings", bad, http.StatusUnprocessableEntity)

	quota := call[dtos.QuotaResponse](t, admin, http.MethodGet, "/api/subtitles/quota", nil, http.StatusOK)
	if quota.Remaining != nil || quota.Problem != "" {
		t.Errorf("quota before any OpenSubtitles call = %+v, want unknown", quota)
	}
}
