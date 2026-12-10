package activity

import (
	"slices"
	"testing"

	"magpie/internal/activity/api"
)

func TestHandlersSubscribeToEveryDurableEvent(t *testing.T) {
	want := DurableEventTypes()
	if len(want) == 0 {
		t.Fatal("no durable event types")
	}
	for _, excluded := range []string{api.TypeAttentionChanged, api.TypeNotificationCreated} {
		if slices.Contains(want, excluded) {
			t.Errorf("Activity subscribes to its own %s", excluded)
		}
	}
	h := newHarness(t)
	for _, handler := range h.handlers {
		if !slices.Equal(handler.EventTypes, want) {
			t.Errorf("%s subscribes to %d types, want all %d durable events", handler.Name, len(handler.EventTypes), len(want))
		}
	}
}
