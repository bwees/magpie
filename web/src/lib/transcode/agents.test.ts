import { describe, expect, it } from 'vitest';
import type { AgentDeviceResponse, AgentResponse } from '$lib/sdk';
import { StatusTone } from '$lib/components/status';
import { agentStatus } from './agent-status';
import {
	Capability,
	CapabilityStatus,
	formatBytes,
	formatLinkSpeed,
	gpuSlotsLabel,
	slotRange,
	SLOTS_OVERRIDE,
	summarizeCapability
} from './agents';
import { AGENT_IMAGE, dockerRunCommand, SECRET_PLACEHOLDER } from './docker-run';

const SERVER = 'http://magpie.lan:3000';
const SESSION_ERROR = 'OpenEncodeSessionEx failed';

function device(
	id: string,
	results: Partial<Record<Capability, string | true>>
): AgentDeviceResponse {
	return {
		id,
		vendor: 'NVIDIA',
		name: 'GPU',
		driver: '560',
		maxSessions: 0,
		healthy: true,
		slots: 1,
		capabilities: Object.entries(results).map(([capability, result]) => ({
			capability,
			ok: result === true,
			error: result === true ? '' : result,
			testedAt: ''
		}))
	};
}

function agent(...devices: AgentDeviceResponse[]): AgentResponse {
	return {
		id: 'A',
		hostname: 'gpu-box',
		version: '1',
		ffmpegVersion: '7',
		mode: 'DOWNLOAD_FIRST',
		slotsOverride: null,
		online: true,
		draining: false,
		lastSeenAt: '',
		scratchFreeBytes: 0,
		throughputBps: 0,
		lifetimeSavedBytes: 0,
		usableSlots: 0,
		devices
	};
}

describe('summarizeCapability', () => {
	it('passes when any device passed', () => {
		const a = agent(
			device('cuda:0', { [Capability.ENC_AV1_10]: SESSION_ERROR }),
			device('cuda:1', { [Capability.ENC_AV1_10]: true })
		);
		expect(summarizeCapability(a, Capability.ENC_AV1_10)).toEqual({
			status: CapabilityStatus.PASSED,
			errors: []
		});
	});

	it('fails with every device error when none passed', () => {
		const a = agent(device('cuda:0', { [Capability.ENC_AV1_10]: SESSION_ERROR }));
		expect(summarizeCapability(a, Capability.ENC_AV1_10)).toEqual({
			status: CapabilityStatus.FAILED,
			errors: [SESSION_ERROR]
		});
	});

	it('is untested without results', () => {
		expect(summarizeCapability(agent(), Capability.WHISPER_VULKAN).status).toBe(
			CapabilityStatus.UNTESTED
		);
	});
});

describe('formatting', () => {
	it.each([
		[0, '0 B'],
		[999, '999 B'],
		[1_500_000, '1.5 MB'],
		[512_000_000_000, '512 GB']
	])('formats %d bytes as %s', (bytes, text) => {
		expect(formatBytes(bytes)).toBe(text);
	});

	it('shows link speed in bits and a dash before any transfer', () => {
		expect(formatLinkSpeed(0)).toBe('—');
		expect(formatLinkSpeed(125_000_000)).toBe('1.0 Gbit/s');
	});

	it('names each GPU’s own slot limit when the GPUs differ', () => {
		const capped = { ...device('cuda:0', {}), name: 'GTX 1660', slots: 1 };
		const open = { ...device('cuda:1', {}), name: 'RTX 4080', slots: 2 };

		expect(gpuSlotsLabel(agent(capped, open))).toBe('GTX 1660: 1 · RTX 4080: 2');
		expect(gpuSlotsLabel(agent(open, { ...open, id: 'cuda:2' }))).toBe('2 per GPU');
		expect(gpuSlotsLabel(agent())).toBe('—');
	});

	it('offers every slot override from drain to the maximum', () => {
		expect(slotRange()).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8]);
		expect(slotRange().at(-1)).toBe(SLOTS_OVERRIDE.MAX);
	});
});

describe('agentStatus', () => {
	it('names an online, paused or offline agent with its status tone', () => {
		const online = agent();
		expect(agentStatus(online)).toEqual({ label: 'Online', tone: StatusTone.DONE });
		expect(agentStatus({ ...online, draining: true })).toEqual({
			label: 'Paused',
			tone: StatusTone.WAITING
		});
		expect(agentStatus({ ...online, online: false, draining: true })).toEqual({
			label: 'Offline',
			tone: StatusTone.ACTION
		});
	});
});

describe('dockerRunCommand', () => {
	it('points the agent at the server with a secret placeholder', () => {
		const command = dockerRunCommand(SERVER);
		expect(command).toContain(`MAGPIE_URL=${SERVER}`);
		expect(command).toContain(`MAGPIE_AGENT_SECRET=${SECRET_PLACEHOLDER}`);
		expect(command).toContain('NVIDIA_DRIVER_CAPABILITIES=compute,video,utility,graphics');
		expect(command.endsWith(AGENT_IMAGE)).toBe(true);
	});
});
