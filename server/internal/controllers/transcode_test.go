package controllers

import (
	"slices"
	"testing"

	"magpie/internal/domain"
)

func TestAgentResponseHasUsableSlotsAndEachGPUsLimit(t *testing.T) {
	two := 2
	agent := domain.Agent{Online: true, SlotsOverride: &two, Devices: []domain.AgentDevice{
		{ID: "capped", Healthy: true, MaxSessions: 1}, {ID: "healthy", Healthy: true}, {ID: "unhealthy"},
	}}

	got := agentResponse(agent, 1)

	limits := []int{got.Devices[0].Slots, got.Devices[1].Slots, got.Devices[2].Slots}
	if want := []int{1, two, two}; !slices.Equal(limits, want) || got.UsableSlots != 1+two {
		t.Fatalf("per-GPU limits %v (want %v), usable %d (want %d)", limits, want, got.UsableSlots, 1+two)
	}
}
