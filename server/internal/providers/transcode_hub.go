package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"

	"magpie/internal/agentproto"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
)

var ErrAgentNotConnected = apperr.New(apperr.KindConflict, "agent_not_connected", "the agent is not connected")

type envelopeID string

// frameSender is one agent's open control channel.
type frameSender interface {
	// Greet sends the Welcome. Frames passed to send wait until it is out, since an agent expects the
	// Welcome first.
	Greet(ctx context.Context, welcome agentproto.Envelope) error
	Send(ctx context.Context, env agentproto.Envelope) error
	// Replaced closes a channel that a newer connection from the same agent took over.
	Replaced()
}

// AgentHub tracks the connected agents so the server can push frames to them, the jobs whose scratch
// each one kept across a restart, and the devices that turned down an offer as busy.
type AgentHub struct {
	mu        sync.Mutex
	conns     map[domain.AgentID]frameSender
	resumable map[domain.AgentID][]agentproto.ResumableJob
	busy      map[domain.SlotKey]bool
}

func NewAgentHub() *AgentHub {
	return &AgentHub{
		conns:     map[domain.AgentID]frameSender{},
		resumable: map[domain.AgentID][]agentproto.ResumableJob{},
		busy:      map[domain.SlotKey]bool{},
	}
}

// MarkBusy keeps offers off a device that rejected one as DEVICE_BUSY until ClearBusy.
func (h *AgentHub) MarkBusy(key domain.SlotKey) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.busy[key] = true
}

// ClearBusy lets the agent's devices take offers again once it reports what it runs.
func (h *AgentHub) ClearBusy(id domain.AgentID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clearBusyLocked(id)
}

func (h *AgentHub) clearBusyLocked(id domain.AgentID) {
	maps.DeleteFunc(h.busy, func(key domain.SlotKey, _ bool) bool { return key.Agent == id })
}

// Busy lists the devices that rejected an offer as busy since their agent last reported.
func (h *AgentHub) Busy() map[domain.SlotKey]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.busy)
}

// setResumable records the jobs an agent kept scratch for, from its latest Hello.
func (h *AgentHub) setResumable(id domain.AgentID, jobs []agentproto.ResumableJob) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resumable[id] = jobs
}

// resumableHold is an agent that can resume a job from its scratch, if the source still has etag.
type resumableHold struct {
	Agent domain.AgentID
	ETag  string
}

// Resumable lists the jobs connected agents can resume.
func (h *AgentHub) Resumable() map[domain.JobID]resumableHold {
	h.mu.Lock()
	defer h.mu.Unlock()
	holds := map[domain.JobID]resumableHold{}
	for agent, jobs := range h.resumable {
		if _, connected := h.conns[agent]; !connected {
			continue
		}
		for _, job := range jobs {
			holds[job.Job] = resumableHold{Agent: agent, ETag: job.SourceETag}
		}
	}
	return holds
}

// Resumed forgets that the agent holds a job's scratch, once it has taken the job up again.
func (h *AgentHub) Resumed(id domain.AgentID, job domain.JobID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resumable[id] = slices.DeleteFunc(slices.Clone(h.resumable[id]), func(r agentproto.ResumableJob) bool { return r.Job == job })
}

// Join attaches the agent, then sends its Welcome. A scheduling pass that runs once the agent has its
// Welcome finds it attached.
func (h *AgentHub) Join(ctx context.Context, hello agentproto.Hello, conn frameSender, welcome agentproto.Envelope) error {
	h.setResumable(hello.AgentID, hello.ResumableJobs)
	h.attach(hello.AgentID, conn)
	return conn.Greet(ctx, welcome)
}

func (h *AgentHub) attach(id domain.AgentID, conn frameSender) {
	h.mu.Lock()
	previous := h.conns[id]
	h.conns[id] = conn
	h.clearBusyLocked(id)
	h.mu.Unlock()
	if previous != nil {
		previous.Replaced()
	}
}

// Detach forgets conn unless a newer connection already replaced it, and reports whether it did.
func (h *AgentHub) Detach(id domain.AgentID, conn frameSender) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[id] != conn {
		return false
	}
	delete(h.conns, id)
	h.clearBusyLocked(id)
	return true
}

func (h *AgentHub) IsConnected(id domain.AgentID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.conns[id]
	return ok
}

// Connected lists the agents with an open control channel.
func (h *AgentHub) Connected() []domain.AgentID {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make([]domain.AgentID, 0, len(h.conns))
	for id := range h.conns {
		ids = append(ids, id)
	}
	return ids
}

// Send writes one frame to the agent, or returns ErrAgentNotConnected.
func (h *AgentHub) Send(ctx context.Context, id domain.AgentID, messageType agentproto.MessageType, body any) error {
	h.mu.Lock()
	conn, ok := h.conns[id]
	h.mu.Unlock()
	if !ok {
		return ErrAgentNotConnected
	}
	env, err := NewEnvelope(messageType, body)
	if err != nil {
		return err
	}
	return conn.Send(ctx, env)
}

func NewEnvelope(messageType agentproto.MessageType, body any) (agentproto.Envelope, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return agentproto.Envelope{}, fmt.Errorf("encoding %s: %w", messageType, err)
	}
	return agentproto.Envelope{Type: messageType, ID: string(domain.NewID[envelopeID]()), Body: raw}, nil
}
