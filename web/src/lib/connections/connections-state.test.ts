import { describe, expect, it, vi } from 'vitest';
import { HttpError } from '@oazapfts/runtime';
import type { LiveConnection, LiveHandler } from '$lib/live/live-connection';
import type { LiveMessage } from '$lib/live/protocol';
import { ConnectionsState } from './connections-state.svelte';
import { HealthStatus, SERVICE_HEALTH_CHANGED, SERVICES, Service, updateFor } from './services';

const REFUSED = 'connection refused';
const BAD_REQUEST = 400;

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() } }));

class FakeLive {
	readonly handlers = new Map<string, LiveHandler>();

	on(type: string, handler: LiveHandler) {
		this.handlers.set(type, handler);
		return () => this.handlers.delete(type);
	}

	onReset() {
		return () => {};
	}

	emit(type: string, data: unknown) {
		this.handlers.get(type)?.({ seq: 1, epoch: 'E', type, topic: '', data } as LiveMessage);
	}
}

describe('ConnectionsState', () => {
	it('follows ServiceHealthChanged on the live socket', () => {
		const live = new FakeLive();
		const state = new ConnectionsState(live as unknown as LiveConnection);

		live.emit(SERVICE_HEALTH_CHANGED, {
			service: Service.JELLYFIN,
			healthy: false,
			error: REFUSED
		});
		expect(state.health[Service.JELLYFIN].status).toBe(HealthStatus.UNHEALTHY);
		expect(state.health[Service.JELLYFIN].error).toBe(REFUSED);

		live.emit(SERVICE_HEALTH_CHANGED, { service: Service.JELLYFIN, healthy: true, error: '' });
		expect(state.health[Service.JELLYFIN].status).toBe(HealthStatus.HEALTHY);

		state.destroy();
		expect(live.handlers.size).toBe(0);
	});

	it('tracks unsaved edits per service', () => {
		const state = new ConnectionsState();
		const form = state.forms[Service.PROWLARR];
		form.load({ url: 'http://prowlarr:9696', apiKey: '••••••••' });
		expect(form.dirty).toBe(false);
		form.values.url = 'http://prowlarr:9697';
		expect(form.dirty).toBe(true);
		expect(state.forms[Service.TMDB].dirty).toBe(false);
		form.discard();
		expect(form.dirty).toBe(false);
	});
});

const sdk = vi.hoisted(() => ({
	updateConnections: vi.fn(),
	probeConnection: vi.fn()
}));

vi.mock('$lib/sdk', async (importOriginal) => ({
	...(await importOriginal<typeof import('$lib/sdk')>()),
	...sdk
}));

const PROWLARR_URL = 'http://prowlarr:9696';
const DRAFT_URL = 'http://prowlarr:9697';
const STORED_KEY = '••••••••';

function prowlarrState(): ConnectionsState {
	const state = new ConnectionsState();
	state.forms[Service.PROWLARR].load({ url: PROWLARR_URL, apiKey: STORED_KEY });
	return state;
}

function probeResult(status: HealthStatus, error = '') {
	return { service: Service.PROWLARR, status, version: '', detail: '', error };
}

describe('ConnectionsState test', () => {
	it('probes the draft values and saves nothing', async () => {
		sdk.probeConnection.mockResolvedValueOnce(probeResult(HealthStatus.HEALTHY));
		const state = prowlarrState();
		state.forms[Service.PROWLARR].values.url = DRAFT_URL;

		const result = await state.test(Service.PROWLARR);

		expect(result?.passed).toBe(true);
		expect(sdk.probeConnection).toHaveBeenCalledWith('prowlarr', {
			prowlarr: { url: DRAFT_URL, apiKey: STORED_KEY }
		});
		expect(sdk.updateConnections).not.toHaveBeenCalled();
		expect(state.forms[Service.PROWLARR].dirty).toBe(true);
	});

	it('keeps a failed test on the form until the next test', async () => {
		sdk.probeConnection.mockResolvedValueOnce(probeResult(HealthStatus.UNHEALTHY, REFUSED));
		const state = prowlarrState();
		const form = state.forms[Service.PROWLARR];

		await state.test(Service.PROWLARR);
		expect(form.lastTest?.passed).toBe(false);
		expect(form.lastTest?.error).toBe(REFUSED);
		expect(form.lastTest?.testedAt).toBeTruthy();

		sdk.probeConnection.mockRejectedValueOnce(
			new HttpError(BAD_REQUEST, { detail: 'URL needs http:// or https://' }, new Headers())
		);
		await state.test(Service.PROWLARR);
		expect(form.lastTest?.passed).toBe(false);
		expect(form.lastTest?.error).toContain('http');
	});
});

describe('ConnectionsState save bar', () => {
	it('counts changed fields across services, then discards and saves them', async () => {
		const state = prowlarrState();
		state.forms[Service.TMDB].load({ apiKey: '' });
		state.forms[Service.PROWLARR].values.url = DRAFT_URL;
		state.forms[Service.TMDB].values.apiKey = 'key';
		expect(state.dirtyCount).toBe(2);

		state.discard();
		expect(state.dirtyCount).toBe(0);

		state.forms[Service.PROWLARR].values.url = DRAFT_URL;
		sdk.updateConnections.mockResolvedValueOnce({
			tmdb: { apiKey: '' },
			qbittorrent: { url: '', apiKey: '', category: '' },
			prowlarr: { url: DRAFT_URL, apiKey: STORED_KEY },
			jellyfin: { url: '', apiKey: '' },
			openSubtitles: { username: '', password: '' },
			health: []
		});
		expect(await state.save()).toBe(true);
		expect(sdk.updateConnections).toHaveBeenCalledWith({
			prowlarr: { url: DRAFT_URL, apiKey: STORED_KEY }
		});
		expect(state.dirtyCount).toBe(0);
	});
});

describe('updateFor', () => {
	it('names only the one service', () => {
		expect(updateFor(SERVICES[Service.OPENSUBTITLES], { username: 'u', password: 'p' })).toEqual({
			openSubtitles: { username: 'u', password: 'p' }
		});
	});
});
