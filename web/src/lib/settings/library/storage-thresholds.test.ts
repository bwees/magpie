import { describe, expect, it, vi } from 'vitest';
import type { StorageThresholdsResponse } from '$lib/sdk';
import { StorageThresholdsManager, type StorageThresholdsApi } from './storage-thresholds.svelte';

const STORED: StorageThresholdsResponse = {
	neverWatchedDays: 90,
	staleDays: 365,
	finishedSeasonDays: 180,
	largeGbPerHour: 8
};

function fakeApi(): StorageThresholdsApi {
	return {
		get: vi.fn(async () => ({ ...STORED })),
		set: vi.fn(async (request) => ({ ...request }) as StorageThresholdsResponse)
	};
}

const notifier = () => ({ success: vi.fn(), error: vi.fn() });

describe('StorageThresholdsManager', () => {
	it('counts changed thresholds for the save bar, then discards them', async () => {
		const manager = new StorageThresholdsManager(fakeApi(), notifier());
		await manager.load();
		manager.draft.staleDays = 30;
		manager.draft.largeGbPerHour = 4;
		expect(manager.dirtyCount).toBe(2);

		manager.discard();
		expect(manager.dirtyCount).toBe(0);
		expect(manager.draft.staleDays).toBe(STORED.staleDays);
	});

	it('keeps the edits and reports false when a value is out of range or the server fails', async () => {
		const api = fakeApi();
		const manager = new StorageThresholdsManager(api, notifier());
		await manager.load();

		manager.draft.staleDays = -1;
		expect(await manager.save()).toBe(false);
		expect(manager.dirtyCount).toBe(1);

		manager.draft.staleDays = 30;
		vi.mocked(api.set).mockRejectedValueOnce(new Error('down'));
		expect(await manager.save()).toBe(false);
		expect(manager.dirtyCount).toBe(1);

		expect(await manager.save()).toBe(true);
		expect(manager.dirtyCount).toBe(0);
	});
});
