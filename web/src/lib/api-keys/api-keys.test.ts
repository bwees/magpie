import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiKeysManager } from './api-keys-manager.svelte';

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const sdk = vi.hoisted(() => ({
	listApiKeys: vi.fn(),
	createApiKey: vi.fn(),
	deleteApiKey: vi.fn()
}));

vi.mock('$lib/sdk', async (importOriginal) => ({
	...(await importOriginal<typeof import('$lib/sdk')>()),
	...sdk
}));

const ROW = { id: 'k1', name: 'Everyfin', owner: 'admin', createdAt: '2026-12-28T12:00:00Z' };

describe('ApiKeysManager', () => {
	let manager: ApiKeysManager;

	beforeEach(async () => {
		vi.clearAllMocks();
		sdk.listApiKeys.mockResolvedValue([]);
		sdk.createApiKey.mockResolvedValue({ ...ROW, key: 'SECRET' });
		manager = new ApiKeysManager();
		await manager.load();
		manager.openDialog();
	});

	it('shows the text of a new key until the dialog opens again', async () => {
		manager.name = '  Everyfin ';
		await manager.create();

		expect(sdk.createApiKey).toHaveBeenCalledWith({ name: 'Everyfin' });
		expect(manager.created).toBe('SECRET');
		expect(manager.keys).toEqual([ROW]);

		manager.openDialog();
		expect(manager.created).toBe('');
	});

	it('stays open until the text of the new key is there', async () => {
		manager.name = 'Everyfin';
		const creating = manager.create();
		manager.setDialogOpen(false);
		expect(manager.dialogOpen).toBe(true);

		await creating;
		manager.setDialogOpen(false);
		expect(manager.dialogOpen).toBe(false);
	});

	it('keeps a key that the server did not delete', async () => {
		manager.name = 'Everyfin';
		await manager.create();
		sdk.deleteApiKey.mockRejectedValueOnce(new Error('down'));

		manager.confirming = ROW;
		await manager.deleteConfirmed();
		expect(manager.keys).toEqual([ROW]);

		manager.confirming = ROW;
		await manager.deleteConfirmed();
		expect(manager.keys).toEqual([]);
	});
});
