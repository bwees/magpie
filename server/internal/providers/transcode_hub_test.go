package providers

import (
	"context"
	"testing"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

// welcomeWitness records whether the hub knew the agent and its resumable jobs when its Welcome went out.
type welcomeWitness struct {
	hub               *AgentHub
	hello             agentproto.Hello
	attachedAtWelcome bool
}

func (w *welcomeWitness) Greet(context.Context, agentproto.Envelope) error {
	w.attachedAtWelcome = w.hub.IsConnected(w.hello.AgentID) && len(w.hub.Resumable()) == len(w.hello.ResumableJobs)
	return nil
}

func (w *welcomeWitness) Send(context.Context, agentproto.Envelope) error { return nil }

func (w *welcomeWitness) Replaced() {}

func TestDetachingAReplacedChannelKeepsTheAgentAttached(t *testing.T) {
	hub := NewAgentHub()
	id := domain.NewID[domain.AgentID]()
	old, current := &welcomeWitness{hub: hub}, &welcomeWitness{hub: hub}
	hub.attach(id, old)
	hub.attach(id, current)

	if hub.Detach(id, old) {
		t.Fatal("detaching the replaced channel reported the agent gone")
	}
	if !hub.IsConnected(id) {
		t.Fatal("the agent lost its newer channel")
	}
	if !hub.Detach(id, current) || hub.IsConnected(id) {
		t.Fatal("detaching the current channel kept the agent attached")
	}
}

func TestReconnectingClearsBusyDevices(t *testing.T) {
	hub := NewAgentHub()
	id := domain.NewID[domain.AgentID]()
	hub.MarkBusy(domain.SlotKey{Agent: id, Device: "cuda:0"})

	hub.attach(id, &welcomeWitness{hub: hub})

	if busy := hub.Busy(); len(busy) != 0 {
		t.Fatalf("busy = %v, want none after a new Hello", busy)
	}
}

func TestAgentIsAttachedBeforeItsWelcome(t *testing.T) {
	hub := NewAgentHub()
	hello := agentproto.Hello{
		AgentID:       domain.NewID[domain.AgentID](),
		ResumableJobs: []agentproto.ResumableJob{{Job: domain.NewID[domain.JobID](), SourceETag: "kept-scratch"}},
	}
	witness := &welcomeWitness{hub: hub, hello: hello}

	if err := hub.Join(context.Background(), hello, witness, agentproto.Envelope{Type: agentproto.TypeWelcome}); err != nil {
		t.Fatal(err)
	}

	if !witness.attachedAtWelcome {
		t.Fatal("the Welcome went out before the hub knew the agent and its resumable jobs")
	}
}
