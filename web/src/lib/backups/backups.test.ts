import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { BackupResponse } from '$lib/sdk';
import { BackupsState, restoreSummary, type RestartWatch } from './backups-state.svelte';

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const sdk = vi.hoisted(() => ({
	listBackups: vi.fn(),
	createBackup: vi.fn(),
	restoreBackup: vi.fn()
}));

vi.mock('$lib/sdk', async (importOriginal) => ({
	...(await importOriginal<typeof import('$lib/sdk')>()),
	...sdk
}));

const BACKUP: BackupResponse = {
	name: 'magpie-2026-12-01T03-00-00Z.db',
	kind: 'DAILY',
	size: 4_509_715_661,
	createdAt: '2026-12-01T03:00:00Z'
};

function watch(answers: boolean[]): RestartWatch & { reloads: number } {
	const result = {
		reloads: 0,
		ping: vi.fn(async () => {
			if (!(answers.shift() ?? true)) throw new Error('down');
		}),
		wait: vi.fn(async () => undefined),
		reload: () => {
			result.reloads += 1;
		}
	};
	return result;
}

describe('BackupsState restore', () => {
	beforeEach(() => {
		vi.clearAllMocks();
		sdk.listBackups.mockResolvedValue([BACKUP]);
		sdk.restoreBackup.mockResolvedValue({ restarting: true });
	});

	it('names the date, kind and size of the backup in the confirm', () => {
		const summary = restoreSummary(BACKUP, 'UTC');
		expect(summary).toContain('December 1, 2026');
		expect(summary).toContain('Daily');
		expect(summary).toContain('4.2 GB');
	});

	it('waits for the server to come back after the restart, then reloads the page', async () => {
		const restart = watch([false, false, true]);
		const backups = new BackupsState(restart);
		await backups.load();

		backups.askToRestore(BACKUP);
		expect(backups.confirming).toBe(BACKUP);
		await backups.restoreConfirmed();

		expect(sdk.restoreBackup).toHaveBeenCalledWith(BACKUP.name);
		expect(restart.ping).toHaveBeenCalledTimes(3);
		expect(restart.reloads).toBe(1);
	});

	it('does not reload when the server refuses the restore', async () => {
		sdk.restoreBackup.mockRejectedValueOnce(new Error('busy'));
		const restart = watch([]);
		const backups = new BackupsState(restart);

		backups.askToRestore(BACKUP);
		await backups.restoreConfirmed();

		expect(restart.reloads).toBe(0);
		expect(backups.restarting).toBe(false);
	});
});
