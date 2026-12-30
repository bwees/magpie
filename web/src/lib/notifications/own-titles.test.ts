import { describe, expect, it, vi } from 'vitest';
import type { MeResponse } from '$lib/sdk';
import { SessionState } from '$lib/session/session.svelte';
import { OwnTitlesSetting } from './own-titles.svelte';

vi.mock('svelte-sonner', () => ({ toast: { error: vi.fn() } }));

const ME: MeResponse = {
	id: 'U1',
	username: 'ann',
	displayName: 'Ann',
	role: 'REQUESTER',
	localAdmin: false,
	jellyfin: true,
	onlyOwnTitles: false,
	setupInProgress: false,
	permissions: {
		autoApproveMovies: false,
		autoApproveTv: false,
		viewOthersRequests: false,
		reportIssues: true,
		manageFiles: false
	}
};

describe('OwnTitlesSetting', () => {
	it('saves the choice and shows the saved user', async () => {
		const session = new SessionState();
		session.signedIn(ME);
		const save = vi.fn(async (body: { onlyOwnTitles?: boolean }) => ({ ...ME, ...body }));
		const setting = new OwnTitlesSetting(session, save);

		await setting.set(true);

		expect(save).toHaveBeenCalledWith({ onlyOwnTitles: true });
		expect(setting.on).toBe(true);
		expect(setting.saving).toBe(false);
	});

	it('keeps the old choice when saving fails', async () => {
		const session = new SessionState();
		session.signedIn(ME);
		const setting = new OwnTitlesSetting(session, async () => {
			throw new Error('Jellyfin is not reachable');
		});

		await setting.set(true);

		expect(setting.on).toBe(false);
	});
});
