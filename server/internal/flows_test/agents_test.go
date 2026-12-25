package flows_test

import (
	"net/http"
	"testing"

	"magpie/internal/transcode"
	"magpie/internal/transcode/api/agentproto"

	"github.com/coder/websocket/wsjson"
)

const agentsPath = "/api/transcode/agents"

// The agent socket checks the shared secret itself, so the session gate lets it through even before setup.
func TestAgentRegistersWithoutASessionAndAdminsSeeIt(t *testing.T) {
	h := boot(t)
	agent := connectAgent(h, agentproto.CapEncHEVC10)
	var welcome agentproto.Envelope
	if err := wsjson.Read(t.Context(), agent.conn, &welcome); err != nil || welcome.Type != agentproto.TypeWelcome {
		t.Fatalf("got %+v, %v; want WELCOME", welcome, err)
	}

	h.signInAsAdmin()
	agents := h.admin.Get[[]transcode.AgentResponse](agentsPath, nil)
	if len(agents) != 1 || agents[0].ID != string(agent.id) || !agents[0].Online {
		t.Fatalf("agents = %+v, want the connected agent online", agents)
	}
}

func TestAgentEndpointsNextToTheSocketStillNeedASession(t *testing.T) {
	h := boot(t)
	h.signInAsAdmin()
	visitor := h.browser()

	visitor.Fails("unauthorized", http.MethodGet, agentsPath, nil)
	// An agent ID that starts like the socket path must not slip past the gate.
	visitor.Fails("unauthorized", http.MethodPatch, agentproto.ControlPath+"x", nil)
}
