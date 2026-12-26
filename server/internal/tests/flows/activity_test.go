package flows_test

import (
	"context"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
)

func TestActivityProjectsPublishedEvents(t *testing.T) {
	h := boot(t)
	title := domain.NewID[domain.TitleID]()

	h.Deliver(t, events.TitleAdded{Title: title, Kind: domain.MediaKindMovie, Origin: domain.OriginManual})

	updates := h.published(func(e events.ProjectionUpdated) bool { return e.Projection == events.ProjectionPipeline })
	if len(updates) != 1 || updates[0].Title == nil || *updates[0].Title != title {
		t.Errorf("pipeline updates = %+v, want one for the title", updates)
	}
	reader := h.Get[*repositories.ActivityRepository]()
	rows, err := reader.Pipeline(context.Background(), title)
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := reader.Timeline(context.Background(), title, false, domain.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Stage != domain.StageRequested || len(timeline) != 1 {
		t.Errorf("pipeline = %+v, timeline = %+v; want one REQUESTED row and one entry", rows, timeline)
	}
}
