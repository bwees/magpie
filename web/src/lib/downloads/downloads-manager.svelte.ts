import { SvelteSet } from 'svelte/reactivity';
import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	listDownloads,
	removeDownload,
	type DownloadProgressed,
	type DownloadResponse
} from '$lib/sdk';
import type { LiveConnection } from '$lib/live/live-connection';
import { LoadStatus } from '$lib/load-status';
import { DownloadEvent, isActive, nanosecondsToSeconds } from './downloads';

export interface DownloadsApi {
	list: () => Promise<DownloadResponse[]>;
	remove: (id: string, deleteData: boolean) => Promise<unknown>;
}

export interface Notifier {
	success: (message: string, options?: { description?: string }) => void;
	error: (message: string, options?: { description?: string }) => void;
}

const sdkApi: DownloadsApi = {
	list: () => listDownloads(),
	remove: (id, deleteData) => removeDownload(id, { deleteData })
};

export type DownloadsLive = Pick<LiveConnection, 'on' | 'onReset'>;

const REMOVE_ONLY = 'Remove download';
const REMOVE_AND_DELETE = 'Remove and delete data';
const KEEP_EFFECT = 'qBittorrent stops this torrent. The downloaded files stay on disk.';
const DELETE_EFFECT =
	'qBittorrent stops this torrent and deletes its downloaded files. You cannot undo this.';

/** State and actions behind Activity → Downloads. Progress patches rows in place; grabs and endings reload. */
export class DownloadsManager {
	downloads = $state<DownloadResponse[]>([]);
	status = $state(LoadStatus.LOADING);
	error = $state('');
	/** The download whose remove dialog is open. */
	confirming = $state<DownloadResponse | undefined>();
	/** Deleting the data cannot be undone, so the user must choose it. */
	deleteData = $state(false);
	readonly removing = new SvelteSet<string>();
	/** The seeding and completed downloads fold into one row until the user opens it. */
	showFolded = $state(false);

	readonly #api: DownloadsApi;
	readonly #notify: Notifier;

	constructor(api: DownloadsApi = sdkApi, notify: Notifier = toast) {
		this.#api = api;
		this.#notify = notify;
	}

	/** Download bytes per second across every torrent. */
	get totalSpeed(): number {
		return this.downloads.reduce((total, d) => total + d.speedBps, 0);
	}

	/** Upload bytes per second across every torrent. */
	get totalUpload(): number {
		return this.downloads.reduce((total, d) => total + d.uploadBps, 0);
	}

	get active(): DownloadResponse[] {
		return this.downloads.filter((d) => isActive(d.state));
	}

	/** Seeding, completed, and waiting for import. */
	get folded(): DownloadResponse[] {
		return this.downloads.filter((d) => !isActive(d.state));
	}

	/** Active downloads first, then the folded ones when the user opens them. */
	get shown(): DownloadResponse[] {
		return this.showFolded ? [...this.active, ...this.folded] : this.active;
	}

	/** "1 active · 23 in queue". */
	get countLabel(): string {
		const active = `${this.active.length} active`;
		return this.folded.length > 0 ? `${active} · ${this.folded.length} in queue` : active;
	}

	get foldLabel(): string {
		return this.showFolded
			? 'Hide seeding or completed'
			: `Show ${this.folded.length} seeding or completed`;
	}

	toggleFolded(): void {
		this.showFolded = !this.showFolded;
	}

	async load(): Promise<void> {
		try {
			this.downloads = await this.#api.list();
			this.status = LoadStatus.READY;
			this.error = '';
		} catch (error) {
			if (this.status !== LoadStatus.READY) this.status = LoadStatus.ERROR;
			this.error = apiErrorMessage(error, 'Could not load downloads.');
		}
	}

	/** Returns a cleanup. */
	watch(live: DownloadsLive): () => void {
		const reload = () => void this.load();
		const stops = [
			live.on(DownloadEvent.PROGRESSED, (m) => this.#progress(m.data as DownloadProgressed)),
			live.on(DownloadEvent.GRABBED, reload),
			live.on(DownloadEvent.REJECTED, reload),
			live.on(DownloadEvent.COMPLETED, reload),
			live.on(DownloadEvent.FAILED, reload),
			live.on(DownloadEvent.REMOVED, reload),
			live.onReset(reload)
		];
		return () => stops.forEach((stop) => stop());
	}

	askRemove(download: DownloadResponse): void {
		this.confirming = download;
		this.deleteData = false;
	}

	/** The confirm button names the deletion when the user chose it. */
	get confirmLabel(): string {
		return this.deleteData ? REMOVE_AND_DELETE : REMOVE_ONLY;
	}

	get removeEffect(): string {
		return this.deleteData ? DELETE_EFFECT : KEEP_EFFECT;
	}

	async confirmRemove(): Promise<void> {
		const download = this.confirming;
		if (!download) {
			return;
		}
		this.confirming = undefined;
		this.removing.add(download.id);
		try {
			await this.#api.remove(download.id, this.deleteData);
			this.downloads = this.downloads.filter((d) => d.id !== download.id);
			this.#notify.success('Download removed', { description: download.releaseName });
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not remove the download.'), {
				description: download.releaseName
			});
		} finally {
			this.removing.delete(download.id);
		}
	}

	#progress(event: DownloadProgressed): void {
		const row = this.downloads.find((d) => d.id === event.download);
		if (!row) {
			void this.load();
			return;
		}
		row.state = event.state;
		row.progress = event.progress;
		row.speedBps = event.speedBps;
		row.uploadBps = event.uploadBps;
		row.etaSeconds = nanosecondsToSeconds(event.eta);
		row.ratio = event.ratio;
	}
}
