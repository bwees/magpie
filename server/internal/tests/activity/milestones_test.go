package activity_test

import (
	"net/http"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
)

func TestRequestersSeeOnlyMilestonesAndFinalFailures(t *testing.T) {
	h := newHarness(t)
	title := h.movie()
	file := movieWithFile(h, title)
	h.deliver(events.SearchStarted{Title: title})
	h.deliver(events.JobFailed{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFile: file, Reason: "agent lost"})
	h.deliver(events.JobFailed{Job: domain.NewID[domain.JobID](), Kind: domain.JobKindTranscode, MediaFile: file, Reason: "bad input", Final: true})
	admin := h.serve(&domain.Principal{User: domain.NewID[domain.UserID](), Admin: true})
	requester := h.serve(requesterOf(h, title))

	all := get[[]dtos.TimelineEntryResponse](t, admin, "/api/activity/timeline?title="+string(title), http.StatusOK)
	mine := get[[]dtos.TimelineEntryResponse](t, requester, "/api/activity/timeline?title="+string(title), http.StatusOK)

	milestones := 0
	for _, e := range all {
		if e.Milestone {
			milestones++
		}
	}
	if milestones == 0 || milestones == len(all) {
		t.Fatalf("admin timeline marks %d of %d entries as milestones, want some", milestones, len(all))
	}
	if len(mine) != milestones {
		t.Errorf("requester sees %d entries, want the %d milestones", len(mine), milestones)
	}
	for _, e := range mine {
		if e.Type == events.TypeSearchStarted || (e.Type == events.TypeJobFailed && e.Severity != "ERROR") {
			t.Errorf("requester sees step %s %q", e.Type, e.Text)
		}
	}
	if mine[0].Type != events.TypeJobFailed {
		t.Errorf("newest requester entry = %s, want the final failure", mine[0].Type)
	}
}
