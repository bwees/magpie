package flows_test

import (
	"context"
	"testing"

	activityapi "magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
)

func TestActivityProjectsPublishedEvents(t *testing.T) {
	h := boot(t)
	title := domain.NewID[domain.TitleID]()

	h.Deliver(t, catalogapi.TitleAdded{Title: title, Kind: domain.MediaKindMovie, Origin: domain.OriginManual})

	updates := h.published(func(e activityapi.ProjectionUpdated) bool { return e.Projection == activityapi.ProjectionPipeline })
	if len(updates) != 1 || updates[0].Title == nil || *updates[0].Title != title {
		t.Errorf("pipeline updates = %+v, want one for the title", updates)
	}
	reader := h.Get[activityapi.Reader]()
	rows, err := reader.Pipeline(context.Background(), title)
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := reader.Timeline(context.Background(), title, activityapi.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Stage != activityapi.StageRequested || len(timeline) != 1 {
		t.Errorf("pipeline = %+v, timeline = %+v; want one REQUESTED row and one entry", rows, timeline)
	}
}
