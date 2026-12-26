package activity_test

import (
	"context"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
)

func TestImportedHistoryLandsOnceWithItsOwnTimestampsAndNoNotifications(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	grabbedAt := h.ago(400 * 24 * time.Hour)
	failedAt := grabbedAt.Add(time.Hour)
	rows := []domain.ImportTimelineEvent{
		{Source: "radarr:history:10", Title: title, Kind: domain.ImportGrabbed, ReleaseName: "Dune.2021.1080p-GRP", At: grabbedAt},
		{Source: "radarr:history:11", Title: title, Kind: domain.ImportDownloadFailed, ReleaseName: "Dune.2021.1080p-GRP", Reason: "stalled", At: failedAt},
	}
	for range 2 {
		if err := h.service.ImportTimeline(context.Background(), rows); err != nil {
			t.Fatal(err)
		}
	}

	timeline := h.timeline(title)
	if len(timeline) != 2 {
		t.Fatalf("timeline = %+v, want 2 entries", timeline)
	}
	byType := map[string]domain.TimelineEntry{}
	for _, e := range timeline {
		byType[e.Type] = e
	}
	grabbed, failed := byType[events.TypeReleaseGrabbed], byType[events.TypeDownloadFailed]
	if !grabbed.At.Equal(grabbedAt) || !failed.At.Equal(failedAt) || failed.Severity != domain.SeverityError {
		t.Fatalf("timeline = %+v, want the rows at their own times with the failure as an error", timeline)
	}
	if history := h.history(); len(history) != 2 || history[0].TitleName != movieName {
		t.Fatalf("history = %+v, want 2 rows named %s", history, movieName)
	}
	if items := h.attention(); len(items) != 0 {
		t.Fatalf("attention = %+v, want none", items)
	}
	if sends := h.sends(); len(sends) != 0 {
		t.Fatalf("queued sends = %+v, want none", sends)
	}
}
