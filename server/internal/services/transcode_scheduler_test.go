package services

import (
	"reflect"
	"testing"

	"magpie/internal/agentproto"
	"magpie/internal/domain"
)

const (
	testDevice      = "cuda:0"
	secondDevice    = "/dev/dri/renderD128"
	testDefault     = 1
	geForceSessions = 12
)

type deviceOption func(*domain.AgentDevice)

func passed(c domain.Capability) deviceOption {
	return func(d *domain.AgentDevice) {
		d.Capabilities = append(d.Capabilities, domain.CapabilityTest{Name: string(c), OK: true})
	}
}

func failedTest(c domain.Capability) deviceOption {
	return func(d *domain.AgentDevice) {
		d.Capabilities = append(d.Capabilities, domain.CapabilityTest{Name: string(c), Error: "OpenEncodeSessionEx failed"})
	}
}

func maxSessions(n int) deviceOption {
	return func(d *domain.AgentDevice) { d.MaxSessions = n }
}

func unhealthy() deviceOption {
	return func(d *domain.AgentDevice) { d.Healthy = false }
}

func device(id string, options ...deviceOption) domain.AgentDevice {
	d := domain.AgentDevice{ID: id, Vendor: string(agentproto.VendorNVIDIA), Healthy: true}
	for _, option := range options {
		option(&d)
	}
	return d
}

func onlineAgent(devices ...domain.AgentDevice) domain.Agent {
	return domain.Agent{ID: domain.NewID[domain.AgentID](), Online: true, Devices: devices}
}

func queuedJob(needs domain.Capability) QueuedJob {
	return QueuedJob{ID: domain.NewID[domain.JobID](), Needs: needs}
}

// Seed 8: a stubbed queued job stands in for ticket 24's jobs table.
func TestPlanOffersOnlyToADevicePassingTheTargetCapability(t *testing.T) {
	agentA := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10), failedTest(domain.CapEncAV110)))
	agentB := onlineAgent(device(testDevice, passed(domain.CapEncAV110)))
	first := queuedJob(domain.CapEncAV110)
	second := queuedJob(domain.CapEncAV110)

	offers := Plan([]QueuedJob{first, second}, fleetOf(nil, agentA, agentB))

	want := []Offer{{Job: first.ID, Slot: domain.SlotKey{Agent: agentB.ID, Device: testDevice}}}
	if !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want %+v (agent A has no AV1 encode, B has one slot)", offers, want)
	}
}

// Seed 10.
func TestPlanSkipsADeviceAtItsSessionLimit(t *testing.T) {
	slots := geForceSessions + 1
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10), maxSessions(geForceSessions)))
	agent.SlotsOverride = &slots
	running := map[domain.SlotKey]int{{Agent: agent.ID, Device: testDevice}: geForceSessions}

	if offers := Plan([]QueuedJob{queuedJob(domain.CapEncHEVC10)}, fleetOf(running, agent)); len(offers) != 0 {
		t.Fatalf("offers = %+v, want none: the device runs %d of %d sessions", offers, geForceSessions, geForceSessions)
	}
}

func TestPlanSkipsExcludedAgentsWhileAnotherCouldRunTheJob(t *testing.T) {
	able := device(testDevice, passed(domain.CapEncHEVC10))
	excluded, busy := onlineAgent(able), onlineAgent(able)
	broken := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10), unhealthy()))
	job := queuedJob(domain.CapEncHEVC10)
	job.ExcludedAgents = []domain.AgentID{excluded.ID}
	running := map[domain.SlotKey]int{{Agent: busy.ID, Device: testDevice}: 1}

	if offers := Plan([]QueuedJob{job}, Fleet{Agents: []domain.Agent{excluded, busy}, Running: running, DefaultSlots: testDefault}); len(offers) != 0 {
		t.Fatalf("offers = %+v, want the job to wait for the busy agent", offers)
	}
	offers := Plan([]QueuedJob{job}, Fleet{Agents: []domain.Agent{excluded, broken}, DefaultSlots: testDefault})
	if len(offers) != 1 || offers[0].Slot.Agent != excluded.ID {
		t.Fatalf("offers = %+v, want the excluded agent when the other GPU is broken", offers)
	}
}

func TestPlanPrefersTheDeviceRunningFewestJobs(t *testing.T) {
	busy := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	idle := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	slots := 2
	busy.SlotsOverride = &slots
	idle.SlotsOverride = &slots
	running := map[domain.SlotKey]int{{Agent: busy.ID, Device: testDevice}: 1}
	job := queuedJob(domain.CapEncHEVC10)

	offers := Plan([]QueuedJob{job}, fleetOf(running, busy, idle))

	want := []Offer{{Job: job.ID, Slot: domain.SlotKey{Agent: idle.ID, Device: testDevice}}}
	if !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want %+v", offers, want)
	}
}

func fleetOf(running map[domain.SlotKey]int, agents ...domain.Agent) Fleet {
	return Fleet{Agents: agents, Running: running, DefaultSlots: testDefault}
}

func slotOn(a domain.Agent) domain.SlotKey { return domain.SlotKey{Agent: a.ID, Device: testDevice} }

// Seed 33, the scheduler's part: a retry prefers an agent other than the one that failed it.
func TestPlanPrefersAnAgentOtherThanTheLastAttempts(t *testing.T) {
	agentA := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	agentB := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	agentA.ThroughputBps = 1 << 30
	job := queuedJob(domain.CapEncHEVC10)
	job.LastAgent = &agentA.ID

	offers := Plan([]QueuedJob{job}, fleetOf(nil, agentA, agentB))

	if want := []Offer{{Job: job.ID, Slot: slotOn(agentB)}}; !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want B", offers)
	}
}

// Seed 13, the scheduler's part: an agent back with the job's scratch gets it, even inside its
// avoid window and ahead of a faster agent.
func TestPlanGivesAResumableJobBackToTheAgentHoldingItsScratch(t *testing.T) {
	restarted := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	faster := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	faster.ThroughputBps = 1 << 30
	job := queuedJob(domain.CapEncHEVC10)
	job.Avoid, job.LastAgent, job.ResumableOn = &restarted.ID, &restarted.ID, &restarted.ID

	offers := Plan([]QueuedJob{job}, fleetOf(nil, restarted, faster))

	if want := []Offer{{Job: job.ID, Slot: slotOn(restarted)}}; !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want the restarted agent", offers)
	}
}

// Seed 11, the scheduler's part: an avoided agent isn't offered the job.
func TestPlanSkipsAnAvoidedAgent(t *testing.T) {
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	job := queuedJob(domain.CapEncHEVC10)
	job.Avoid = &agent.ID

	if offers := Plan([]QueuedJob{job}, fleetOf(nil, agent)); len(offers) != 0 {
		t.Fatalf("offers = %+v, want none", offers)
	}
}

func TestPlanNeedsScratchForTheSourceAndTheOutput(t *testing.T) {
	const source = 10 << 30
	tests := []struct {
		name    string
		mode    domain.TransferMode
		scratch int64
		offered bool
	}{
		{"download-first needs 2.2x", domain.TransferDownloadFirst, 22 << 30, true},
		{"download-first refuses less", domain.TransferDownloadFirst, 21 << 30, false},
		{"direct read needs 1.2x", domain.TransferDirectRead, 12 << 30, true},
		{"direct read refuses less", domain.TransferDirectRead, 11 << 30, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
			agent.Mode, agent.ScratchFreeBytes = tt.mode, tt.scratch
			job := queuedJob(domain.CapEncHEVC10)
			job.SourceSize = source

			if offers := Plan([]QueuedJob{job}, fleetOf(nil, agent)); (len(offers) == 1) != tt.offered {
				t.Fatalf("offers = %+v, want offered %v", offers, tt.offered)
			}
		})
	}
}

func TestPlanGivesABusyDownloadFirstAgentOnePrefetch(t *testing.T) {
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	agent.Mode = domain.TransferDownloadFirst
	running := map[domain.SlotKey]int{slotOn(agent): testDefault}
	next, after := queuedJob(domain.CapEncHEVC10), queuedJob(domain.CapEncHEVC10)

	offers := Plan([]QueuedJob{next, after}, fleetOf(running, agent))

	if want := []Offer{{Job: next.ID, Slot: slotOn(agent), Prefetch: true}}; !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want one prefetch", offers)
	}

	fleet := fleetOf(running, agent)
	fleet.Prefetching = map[domain.AgentID]bool{agent.ID: true}
	if offers := Plan([]QueuedJob{after}, fleet); len(offers) != 0 {
		t.Fatalf("offers = %+v, want none: the agent already prefetches", offers)
	}
}

func TestPlanSkipsADeviceItsAgentReportedBusy(t *testing.T) {
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)), device(secondDevice, passed(domain.CapEncHEVC10)))
	agent.Mode = domain.TransferDownloadFirst
	busy := domain.SlotKey{Agent: agent.ID, Device: testDevice}
	second := domain.SlotKey{Agent: agent.ID, Device: secondDevice}
	next, after := queuedJob(domain.CapEncHEVC10), queuedJob(domain.CapEncHEVC10)
	fleet := fleetOf(map[domain.SlotKey]int{busy: testDefault}, agent)
	fleet.Busy = map[domain.SlotKey]bool{busy: true}

	offers := Plan([]QueuedJob{next, after}, fleet)

	if want := []Offer{{Job: next.ID, Slot: second}, {Job: after.ID, Slot: second, Prefetch: true}}; !reflect.DeepEqual(offers, want) {
		t.Fatalf("offers = %+v, want %+v: the busy device takes neither a job nor a prefetch", offers, want)
	}
}

// Seed 21, the scheduler's part, and step 4.
func TestPlanGivesBacklogJobsOnlySlotsNoDownloadCouldUse(t *testing.T) {
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	backlog := queuedJob(domain.CapEncHEVC10)
	backlog.Backlog = true
	download := queuedJob(domain.CapEncHEVC10)

	if offers := Plan([]QueuedJob{download, backlog}, fleetOf(nil, agent)); len(offers) != 1 || offers[0].Job != download.ID {
		t.Fatalf("offers = %+v, want the download job only", offers)
	}

	download.Avoid = &agent.ID
	if offers := Plan([]QueuedJob{download, backlog}, fleetOf(nil, agent)); len(offers) != 0 {
		t.Fatalf("offers = %+v; the slot waits for the download job kept from it for a moment", offers)
	}

	whisper := queuedJob(domain.CapWhisperVulkan)
	if offers := Plan([]QueuedJob{whisper, backlog}, fleetOf(nil, agent)); len(offers) != 1 || offers[0].Job != backlog.ID {
		t.Fatalf("offers = %+v, want the backlog job on a slot the waiting Whisper job can't use", offers)
	}
}

func TestPlanGivesNoBacklogPrefetchADownloadCouldUse(t *testing.T) {
	agent := onlineAgent(device(testDevice, passed(domain.CapEncHEVC10)))
	agent.Mode = domain.TransferDownloadFirst
	running := map[domain.SlotKey]int{slotOn(agent): testDefault}
	backlog := queuedJob(domain.CapEncHEVC10)
	backlog.Backlog = true
	download := queuedJob(domain.CapEncHEVC10)
	download.Avoid = &agent.ID

	if offers := Plan([]QueuedJob{download, backlog}, fleetOf(running, agent)); len(offers) != 0 {
		t.Fatalf("offers = %+v, want no prefetch for the backlog job", offers)
	}
	if offers := Plan([]QueuedJob{backlog}, fleetOf(running, agent)); len(offers) != 1 || !offers[0].Prefetch {
		t.Fatalf("offers = %+v, want the backlog job prefetched when nothing else waits", offers)
	}
}

func TestFreeSlots(t *testing.T) {
	two, zero := 2, 0
	withOverride := func(n *int, a domain.Agent) domain.Agent { a.SlotsOverride = n; return a }
	offline := onlineAgent(device(testDevice))
	offline.Online = false
	draining := onlineAgent(device(testDevice))
	draining.Draining = true

	tests := []struct {
		name    string
		agent   domain.Agent
		running int
		want    int
	}{
		{"default slots", onlineAgent(device(testDevice)), 0, testDefault},
		{"default slots used up", onlineAgent(device(testDevice)), testDefault, 0},
		{"override raises slots", withOverride(&two, onlineAgent(device(testDevice))), 1, 1},
		{"override of zero drains", withOverride(&zero, onlineAgent(device(testDevice))), 0, 0},
		{"session limit caps the override", withOverride(&two, onlineAgent(device(testDevice, maxSessions(1)))), 0, 1},
		{"unhealthy device", onlineAgent(device(testDevice, unhealthy())), 0, 0},
		{"offline agent", offline, 0, 0},
		{"draining agent", draining, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := domain.SlotKey{Agent: tt.agent.ID, Device: testDevice}
			free := FreeSlots([]domain.Agent{tt.agent}, map[domain.SlotKey]int{key: tt.running}, testDefault)
			if free[key] != tt.want {
				t.Fatalf("free slots = %d, want %d", free[key], tt.want)
			}
		})
	}
}

func TestFreeSlotsCountsEachDevice(t *testing.T) {
	agent := onlineAgent(device(testDevice), device(secondDevice))
	running := map[domain.SlotKey]int{{Agent: agent.ID, Device: testDevice}: testDefault}

	free := FreeSlots([]domain.Agent{agent}, running, testDefault)

	want := map[domain.SlotKey]int{{Agent: agent.ID, Device: secondDevice}: testDefault}
	if !reflect.DeepEqual(free, want) {
		t.Fatalf("free = %v, want %v", free, want)
	}
}
