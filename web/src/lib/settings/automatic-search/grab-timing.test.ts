import { beforeEach, describe, expect, it, vi } from 'vitest';
import { GrabTimingManager } from './grab-timing.svelte';

const sdk = vi.hoisted(() => ({
	getAcquisitionSettings: vi.fn(),
	updateAcquisitionSettings: vi.fn()
}));

vi.mock('$lib/sdk', () => ({
	...sdk,
	apiErrorMessage: (_: unknown, fallback: string) => fallback
}));

const SETTINGS = {
	defaultProfileId: 'p1080',
	defaultDelayMinutes: 0,
	settleWindowSeconds: 30,
	trashSyncEnabled: true,
	upgradesEnabled: true
};

describe('GrabTimingManager', () => {
	beforeEach(() => {
		vi.resetAllMocks();
		sdk.getAcquisitionSettings.mockResolvedValue(SETTINGS);
		sdk.updateAcquisitionSettings.mockImplementation(async (request) => request);
	});

	it('saves the wait times and keeps a quality setting that another page changed', async () => {
		const manager = new GrabTimingManager();
		await manager.load();
		manager.draft.defaultDelayMinutes = 5;
		sdk.getAcquisitionSettings.mockResolvedValue({ ...SETTINGS, defaultProfileId: 'p720' });
		expect(manager.dirtyCount).toBe(1);

		expect(await manager.save()).toBe(true);
		expect(sdk.updateAcquisitionSettings).toHaveBeenCalledWith({
			...SETTINGS,
			defaultProfileId: 'p720',
			defaultDelayMinutes: 5
		});
		expect(manager.dirtyCount).toBe(0);
	});

	it('refuses a value out of range and discards it', async () => {
		const manager = new GrabTimingManager();
		await manager.load();
		manager.draft.defaultDelayMinutes = 1441;
		expect(await manager.save()).toBe(false);
		expect(manager.draftError).toMatch(/better release/);

		manager.discard();
		manager.draft.settleWindowSeconds = null;
		expect(await manager.save()).toBe(false);
		expect(manager.draftError).toMatch(/slow indexers/);
		expect(sdk.updateAcquisitionSettings).not.toHaveBeenCalled();
	});
});
