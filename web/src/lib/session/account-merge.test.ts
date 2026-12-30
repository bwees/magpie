import { describe, expect, it, vi } from 'vitest';
import type { MeResponse, UserResponse } from '$lib/sdk';
import { AccountMerge } from './account-merge.svelte';
import { SessionState } from './session.svelte';

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const PERMISSIONS = {
	autoApproveMovies: true,
	autoApproveTv: true,
	viewOthersRequests: true,
	reportIssues: true,
	manageFiles: true
};
const ADMIN: MeResponse = {
	id: 'U1',
	username: 'admin',
	displayName: 'admin',
	role: 'ADMIN',
	localAdmin: true,
	jellyfin: false,
	onlyOwnTitles: false,
	setupInProgress: false,
	permissions: PERMISSIONS
};
const MERGED: MeResponse = { ...ADMIN, id: 'U2', displayName: 'Ann', jellyfin: true };

function user(id: string, change: Partial<UserResponse> = {}): UserResponse {
	return {
		id,
		username: id,
		displayName: id,
		role: 'REQUESTER',
		permissions: PERMISSIONS,
		source: 'JELLYFIN',
		localAdmin: false,
		disabled: false,
		createdAt: '2026-10-12T00:00:00Z',
		...change
	};
}

describe('AccountMerge', () => {
	it('offers the enabled Jellyfin users and shows the merged user', async () => {
		const session = new SessionState();
		session.signedIn(ADMIN);
		const merge = vi.fn(async () => MERGED);
		const account = new AccountMerge(session, {
			users: async () => [
				user('U1', { localAdmin: true }),
				user('U2'),
				user('U3', { disabled: true })
			],
			merge
		});

		await account.load();
		expect(account.users.map((u) => u.id)).toEqual(['U2']);
		expect(account.mergedName).toBeUndefined();

		account.selectedId = 'U2';
		await account.merge();

		expect(merge).toHaveBeenCalledWith('U2');
		expect(session.user?.id).toBe('U2');
		expect(account.mergedName).toBe('Ann');
	});

	it('keeps the local admin when the merge fails', async () => {
		const session = new SessionState();
		session.signedIn(ADMIN);
		const account = new AccountMerge(session, {
			users: async () => [],
			merge: () => Promise.reject(new Error('no'))
		});
		account.confirming = true;

		await account.merge();

		expect(session.user?.id).toBe('U1');
		expect(account.confirming).toBe(false);
	});
});
