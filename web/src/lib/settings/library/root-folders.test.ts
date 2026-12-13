import { describe, expect, it, vi } from 'vitest';
import { HttpError } from '@oazapfts/runtime';
import type { AddRootFolderRequest, HardlinkCheckResponse } from '$lib/sdk';
import { LinkMode, MediaKind } from '$lib/library/library';
import { RootFoldersManager, type RootFoldersApi } from './root-folders-manager.svelte';
import { removeEffect } from './root-folders';

const BAD_REQUEST = 400;
const MISSING_DETAIL = '/missing doesn’t exist or can’t be read';
const TITLES_IN_USE = 212;
const REVIEWS = 3;

const CHECK: HardlinkCheckResponse = {
	downloadPath: '/data/downloads',
	rootFolders: [
		{
			id: 'r1',
			kind: MediaKind.MOVIE,
			path: '/data/movies',
			link: LinkMode.HARDLINK,
			titleCount: 0,
			reviewCount: REVIEWS
		},
		{
			id: 'r3',
			kind: MediaKind.SERIES,
			path: '/data/tv',
			link: LinkMode.HARDLINK,
			titleCount: TITLES_IN_USE,
			reviewCount: 0
		}
	]
};

function fakeApi(): RootFoldersApi & { added: AddRootFolderRequest[] } {
	const added: AddRootFolderRequest[] = [];
	return {
		added,
		check: vi.fn(async () => structuredClone(CHECK)),
		add: vi.fn(async (request: AddRootFolderRequest) => {
			if (request.path === '/missing') {
				throw new HttpError(BAD_REQUEST, { detail: MISSING_DETAIL }, new Headers());
			}
			added.push(request);
			return { id: 'r2', link: LinkMode.COPY, titleCount: 0, reviewCount: 0, ...request };
		}),
		remove: vi.fn(async () => undefined)
	};
}

const notifier = () => ({ success: vi.fn(), error: vi.fn() });

describe('RootFoldersManager', () => {
	it('adds a folder of the chosen kind and reloads the check', async () => {
		const api = fakeApi();
		const manager = new RootFoldersManager(api, notifier());
		await manager.load();
		manager.newKind = MediaKind.SERIES;
		manager.newPath = ' /data/tv ';

		await manager.add();

		expect(api.added).toEqual([{ kind: MediaKind.SERIES, path: '/data/tv' }]);
		expect(manager.newPath).toBe('');
		expect(api.check).toHaveBeenCalledTimes(2);
	});

	it('refuses a relative path and shows the server’s reason for a bad one', async () => {
		const api = fakeApi();
		const manager = new RootFoldersManager(api, notifier());
		await manager.load();

		manager.newPath = 'media';
		await manager.add();
		expect(manager.addError).toContain('absolute');

		manager.newPath = '/missing';
		await manager.add();
		expect(api.added).toHaveLength(0);
		expect(manager.addError).toBe(MISSING_DETAIL);
	});

	it('removes a folder only after the admin confirms', async () => {
		const api = fakeApi();
		const manager = new RootFoldersManager(api, notifier());
		await manager.load();

		manager.askRemove(CHECK.rootFolders[0]);
		expect(manager.pendingRemove?.id).toBe('r1');
		expect(api.remove).not.toHaveBeenCalled();

		manager.cancelRemove();
		expect(manager.pendingRemove).toBeUndefined();
		expect(api.remove).not.toHaveBeenCalled();

		manager.askRemove(CHECK.rootFolders[0]);
		await manager.confirmRemove();
		expect(api.remove).toHaveBeenCalledWith('r1');
		expect(manager.pendingRemove).toBeUndefined();
		expect(manager.folders.map((f) => f.id)).toEqual(['r3']);
	});

	it('offers to remove a folder that holds tracked titles', async () => {
		const manager = new RootFoldersManager(fakeApi(), notifier());
		await manager.load();

		manager.askRemove(CHECK.rootFolders[1]);

		expect(manager.pendingRemove?.id).toBe('r3');
	});
});

describe('removeEffect', () => {
	it('says how many titles stop being tracked', () => {
		expect(removeEffect(CHECK.rootFolders[1])).toContain('212 titles in it stop being tracked');
	});

	it('says nothing about tracked titles when there are none', () => {
		expect(removeEffect(CHECK.rootFolders[0])).not.toContain('tracked');
	});

	it('names the scan review records that removal deletes', () => {
		expect(removeEffect(CHECK.rootFolders[0])).toContain('3 folders waiting in scan review');
	});

	it('says nothing about review records when there are none', () => {
		expect(removeEffect({ ...CHECK.rootFolders[0], reviewCount: 0 })).not.toContain('scan review');
	});
});
