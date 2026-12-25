import { describe, expect, it, vi } from 'vitest';
import { HttpError } from '@oazapfts/runtime';
import { SeedingMode } from '$lib/downloads/downloads';
import type { DownloadOptionsRequest, DownloadOptionsResponse } from '$lib/sdk';
import { patternError, timeoutsError, zeroGoalWarning } from './download-options';
import { DownloadOptionsManager, type DownloadOptionsApi } from './download-options-manager.svelte';

const UNPROCESSABLE = 422;

const STORED: DownloadOptionsResponse = {
	blockedFilesEnabled: true,
	blockedPatterns: ['*.exe', '*.rar'],
	metadataTimeoutMinutes: 5,
	stalledLimitMinutes: 360,
	seedingMode: 'SEED_UNTIL_GOALS',
	seedRatio: 2,
	seedDays: 14
};

function fakeApi(): DownloadOptionsApi & { sent: DownloadOptionsRequest[] } {
	const sent: DownloadOptionsRequest[] = [];
	return {
		sent,
		get: vi.fn(async () => STORED),
		set: vi.fn(async (request: DownloadOptionsRequest) => {
			sent.push(request);
			return { ...request };
		})
	};
}

const notifier = () => ({ success: vi.fn(), error: vi.fn() });

describe('zeroGoalWarning', () => {
	it('warns that a zero goal removes the download and its data at once', () => {
		expect(zeroGoalWarning({ seedRatio: 2, seedDays: 14 })).toBeUndefined();
		expect(zeroGoalWarning({ seedRatio: 0, seedDays: 14 })).toContain('as soon as');
		expect(zeroGoalWarning({ seedRatio: 2, seedDays: 0 })).toContain('as soon as');
	});
});

describe('patternError', () => {
	it('accepts globs and compiling regexes, and rejects the rest', () => {
		expect(patternError('*.iso', STORED.blockedPatterns)).toBeUndefined();
		expect(patternError('regex:^setup\\.', STORED.blockedPatterns)).toBeUndefined();
		expect(patternError('', STORED.blockedPatterns)).toBeDefined();
		expect(patternError('*.EXE', STORED.blockedPatterns)).toContain('already');
		expect(patternError('regex:(', STORED.blockedPatterns)).toContain('compile');
		expect(patternError('extras/*.exe', STORED.blockedPatterns)).toContain('folders');
	});
});

describe('timeoutsError', () => {
	it('checks the ranges from the settings catalogue', () => {
		expect(timeoutsError({ metadataTimeoutMinutes: 5, stalledLimitHours: 6 })).toBeUndefined();
		expect(timeoutsError({ metadataTimeoutMinutes: 0, stalledLimitHours: 6 })).toContain(
			'Metadata'
		);
		expect(timeoutsError({ metadataTimeoutMinutes: 61, stalledLimitHours: 6 })).toContain(
			'Metadata'
		);
		expect(timeoutsError({ metadataTimeoutMinutes: 5, stalledLimitHours: 0.25 })).toContain(
			'Stalled'
		);
		expect(timeoutsError({ metadataTimeoutMinutes: 5, stalledLimitHours: null })).toContain(
			'Stalled'
		);
	});
});

describe('DownloadOptionsManager', () => {
	it('adds and removes patterns, sending the stored options with each change', async () => {
		const api = fakeApi();
		const manager = new DownloadOptionsManager(api, notifier());
		await manager.load();
		manager.timeouts.metadataTimeoutMinutes = 10;

		manager.newPattern = ' *.iso ';
		await manager.addPattern();
		await manager.removePattern('*.exe');

		expect(api.sent[0]).toEqual({ ...STORED, blockedPatterns: ['*.exe', '*.rar', '*.iso'] });
		expect(manager.saved?.blockedPatterns).toEqual(['*.rar', '*.iso']);
		expect(manager.newPattern).toBe('');
		expect(manager.timeouts.metadataTimeoutMinutes).toBe(10);
	});

	it('refuses a bad pattern without asking the server', async () => {
		const api = fakeApi();
		const manager = new DownloadOptionsManager(api, notifier());
		await manager.load();

		manager.newPattern = 'regex:(';
		await manager.addPattern();

		expect(manager.patternError).toBeDefined();
		expect(api.sent).toHaveLength(0);
	});

	it('saves timeouts in minutes with the save bar and validates them first', async () => {
		const api = fakeApi();
		const notify = notifier();
		const manager = new DownloadOptionsManager(api, notify);
		await manager.load();
		expect(manager.timeouts.stalledLimitHours).toBe(6);
		expect(manager.dirtyCount).toBe(0);

		manager.timeouts.stalledLimitHours = 100;
		expect(manager.dirtyCount).toBe(1);
		expect(await manager.save()).toBe(false);
		expect(manager.timeoutsError).toBeDefined();
		expect(api.sent).toHaveLength(0);

		manager.timeouts = { metadataTimeoutMinutes: 15, stalledLimitHours: 12.5 };
		expect(manager.dirtyCount).toBe(2);
		expect(await manager.save()).toBe(true);
		expect(api.sent[0]).toMatchObject({ metadataTimeoutMinutes: 15, stalledLimitMinutes: 750 });
		expect(manager.dirtyCount).toBe(0);
		expect(notify.success).toHaveBeenCalled();
	});

	it('saves the seeding mode at once and the goal with the timeouts in one request', async () => {
		const api = fakeApi();
		const manager = new DownloadOptionsManager(api, notifier());
		await manager.load();
		expect(manager.seedingGoal).toEqual({ seedRatio: 2, seedDays: 14 });

		await manager.setSeedingMode(SeedingMode.DONT_SEED);
		expect(api.sent[0]).toMatchObject({ seedingMode: SeedingMode.DONT_SEED, seedRatio: 2 });

		manager.seedingGoal = { seedRatio: 120, seedDays: 7 };
		expect(await manager.save()).toBe(false);
		expect(manager.seedingGoalError).toContain('ratio');
		expect(api.sent).toHaveLength(1);

		manager.seedingGoal = { seedRatio: 1.5, seedDays: 7 };
		manager.timeouts.metadataTimeoutMinutes = 10;
		await manager.save();
		expect(api.sent).toHaveLength(2);
		expect(api.sent[1]).toMatchObject({
			seedingMode: SeedingMode.DONT_SEED,
			seedRatio: 1.5,
			seedDays: 7,
			metadataTimeoutMinutes: 10
		});
	});

	it('discards the goal and timeout edits', async () => {
		const manager = new DownloadOptionsManager(fakeApi(), notifier());
		await manager.load();
		manager.seedingGoal.seedDays = 0;
		manager.timeouts.metadataTimeoutMinutes = 30;

		manager.discard();

		expect(manager.seedingGoal).toEqual({ seedRatio: 2, seedDays: 14 });
		expect(manager.timeouts.metadataTimeoutMinutes).toBe(5);
		expect(manager.dirtyCount).toBe(0);
	});

	it('toggles the check and reports a rejected save', async () => {
		const api = fakeApi();
		const notify = notifier();
		const manager = new DownloadOptionsManager(api, notify);
		await manager.load();

		await manager.setEnabled(false);
		expect(api.sent[0].blockedFilesEnabled).toBe(false);

		vi.mocked(api.set).mockRejectedValueOnce(
			new HttpError(UNPROCESSABLE, { detail: 'invalid pattern' }, new Headers())
		);
		await manager.setEnabled(true);
		expect(notify.error).toHaveBeenCalledWith('invalid pattern');
		expect(manager.saved?.blockedFilesEnabled).toBe(false);
	});
});
