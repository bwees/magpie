import { toast } from 'svelte-sonner';
import { formatFullDate, formatSize } from '$lib/format';
import {
	apiBaseUrl,
	apiErrorMessage,
	createBackup,
	listBackups,
	restoreBackup,
	type BackupResponse
} from '$lib/sdk';
import { LoadStatus } from '$lib/load-status';

/** Mirrors the Go `db.BackupKind` values. */
export enum BackupKind {
	DAILY = 'DAILY',
	PRE_MIGRATION = 'PRE_MIGRATION',
	PRE_RESTORE = 'PRE_RESTORE',
	MANUAL = 'MANUAL'
}

export const BACKUP_KIND_LABELS: Record<BackupKind, string> = {
	[BackupKind.DAILY]: 'Daily',
	[BackupKind.PRE_MIGRATION]: 'Before upgrade',
	[BackupKind.PRE_RESTORE]: 'Before restore',
	[BackupKind.MANUAL]: 'Manual'
};

/** How often the page asks whether the restarted server answers, and for how long. */
const RESTART_POLL_MS = 2_000;
const RESTART_MAX_POLLS = 60;

/** Waits for the server after a restore and reloads the page when it answers. */
export interface RestartWatch {
	ping: () => Promise<unknown>;
	wait: (ms: number) => Promise<void>;
	reload: () => void;
}

const READY_PATH = '/readyz';

const browserRestart: RestartWatch = {
	ping: async () => {
		const answer = await fetch(apiBaseUrl + READY_PATH);
		if (!answer.ok) throw new Error(answer.statusText);
	},
	wait: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
	reload: () => location.reload()
};

/** "Daily backup from Tuesday, December 1, 2026 at 3:00 AM · 4.2 GB" */
export function restoreSummary(backup: BackupResponse, timeZone?: string): string {
	const kind = BACKUP_KIND_LABELS[backup.kind as BackupKind] ?? backup.kind;
	return `${kind} backup from ${formatFullDate(backup.createdAt, timeZone)} · ${formatSize(backup.size)}`;
}

/** Settings → General: the backup list, "Back up now" and Restore. */
export class BackupsState {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	backups = $state<BackupResponse[]>([]);
	creating = $state(false);
	restoring = $state<string | undefined>();
	/** The server accepted a restore and restarts. The page reloads when it answers again. */
	restarting = $state(false);
	/** The backup whose restore waits for confirmation. */
	confirming = $state<BackupResponse>();

	readonly #restart: RestartWatch;

	constructor(restart: RestartWatch = browserRestart) {
		this.#restart = restart;
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		try {
			this.backups = await listBackups();
			this.status = LoadStatus.READY;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load backups.');
			this.status = LoadStatus.ERROR;
		}
	}

	async create(): Promise<void> {
		this.creating = true;
		try {
			const backup = await createBackup();
			this.backups = [backup, ...this.backups.filter((b) => b.name !== backup.name)];
			toast.success('Backup created', {
				description: `${backup.name} · ${formatSize(backup.size)}`
			});
		} catch (error) {
			toast.error('Backup failed', { description: apiErrorMessage(error) });
		} finally {
			this.creating = false;
		}
	}

	askToRestore(backup: BackupResponse): void {
		this.confirming = backup;
	}

	cancelRestore(): void {
		this.confirming = undefined;
	}

	async restoreConfirmed(): Promise<void> {
		const backup = this.confirming;
		this.confirming = undefined;
		if (backup) await this.#restore(backup.name);
	}

	async #restore(name: string): Promise<void> {
		this.restoring = name;
		try {
			await restoreBackup(name);
		} catch (error) {
			toast.error('Restore failed', { description: apiErrorMessage(error) });
			return;
		} finally {
			this.restoring = undefined;
		}
		this.restarting = true;
		await this.#reloadAfterRestart();
	}

	async #reloadAfterRestart(): Promise<void> {
		for (let poll = 0; poll < RESTART_MAX_POLLS; poll++) {
			await this.#restart.wait(RESTART_POLL_MS);
			try {
				await this.#restart.ping();
				this.#restart.reload();
				return;
			} catch {
				// The server is still restarting.
			}
		}
		this.restarting = false;
		toast.error('Magpie did not come back', {
			description: 'Reload the page when the server is running again.'
		});
	}
}
