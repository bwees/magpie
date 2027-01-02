import type { HistoryEntryResponse, PipelineRowResponse } from '$lib/sdk';
import { BlocklistManager } from '$lib/downloads/blocklist-manager.svelte';
import { DownloadsManager } from '$lib/downloads/downloads-manager.svelte';
import { LoadStatus } from '$lib/load-status';
import { AgentsManager } from '$lib/transcode/agents-manager.svelte';
import { GpuJobsManager } from '$lib/transcode/gpu-jobs-manager.svelte';
import type { LiveEvents } from './activity-source';
import { HistoryCategory } from './event-kinds';
import { HistoryPage, SDK_HISTORY } from './history-page.svelte';
import type { Run } from './run-log';
import { workList, type TitleWork } from './work-list';

/** The panels that slide over the board. */
export enum ActivitySheet {
	BLOCKLIST = 'BLOCKLIST',
	QUEUE = 'QUEUE',
	DOWNLOADED = 'DOWNLOADED'
}

/** Recent on the Activity page shows this many runs. The rest are on the History page. */
export const RECENT_RUNS = 8;

/** A source of work that did not load. */
export interface FailedWork {
	what: string;
	error: string;
	retry: () => void;
}

export interface BoardParts {
	downloads: DownloadsManager;
	jobs: GpuJobsManager;
	agents: AgentsManager;
	blocklist: BlocklistManager;
	history: HistoryPage;
}

function sdkParts(): BoardParts {
	return {
		downloads: new DownloadsManager(),
		jobs: new GpuJobsManager(),
		agents: new AgentsManager(),
		blocklist: new BlocklistManager(),
		history: new HistoryPage(SDK_HISTORY, { category: HistoryCategory.ALL, search: '' })
	};
}

export class ActivityBoard {
	readonly admin: boolean;
	readonly downloads: DownloadsManager;
	readonly jobs: GpuJobsManager;
	readonly agents: AgentsManager;
	readonly blocklist: BlocklistManager;
	readonly history: HistoryPage;

	/** Kept after closing, so the panel keeps its content while it slides out. */
	sheet = $state<ActivitySheet | undefined>();
	sheetOpen = $state(false);

	constructor(admin: boolean, parts: BoardParts = sdkParts()) {
		this.admin = admin;
		this.downloads = parts.downloads;
		this.jobs = parts.jobs;
		this.agents = parts.agents;
		this.blocklist = parts.blocklist;
		this.history = parts.history;
	}

	/** What the user may see. A file manager sees only downloads. */
	get #visible() {
		return this.admin ? [this.downloads, this.jobs, this.agents, this.blocklist] : [this.downloads];
	}

	async load(): Promise<void> {
		await Promise.all([
			...this.#visible.map((part) => part.load()),
			this.admin && this.history.load()
		]);
	}

	/** Loads what the user may see and follows it until the returned function is called. */
	start(live: LiveEvents): () => void {
		void this.load();
		const stops = this.#visible.map((part) => part.watch(live));
		if (this.admin) stops.push(this.history.connect(live));
		return () => stops.forEach((stop) => stop());
	}

	get #workSources(): { what: string; source: DownloadsManager | GpuJobsManager }[] {
		const downloads = { what: 'downloads', source: this.downloads };
		return this.admin ? [downloads, { what: 'GPU jobs', source: this.jobs }] : [downloads];
	}

	get workLoading(): boolean {
		return this.#workSources.some(({ source }) => source.status === LoadStatus.LOADING);
	}

	get failedWork(): FailedWork[] {
		return this.#workSources
			.filter(({ source }) => source.status === LoadStatus.ERROR)
			.map(({ what, source }) => ({ what, error: source.error, retry: () => void source.load() }));
	}

	/** True when nothing on the page loaded, so the page shows one error. */
	get down(): boolean {
		return (
			this.failedWork.length === this.#workSources.length &&
			(!this.admin || this.history.feed.status === LoadStatus.ERROR)
		);
	}

	/** rows are the movies and episodes that the pipeline moves now. */
	work(rows: PipelineRowResponse[]): TitleWork[] {
		return workList({
			downloads: this.downloads.active,
			jobs: this.jobs.running,
			jobDetail: (id) => this.jobs.details.get(id),
			rows
		});
	}

	/** The newest runs that ended well. The others are in "Needs you". */
	get recent(): Run<HistoryEntryResponse>[] {
		return this.history.runs.filter((run) => !run.needsYou).slice(0, RECENT_RUNS);
	}

	open(sheet: ActivitySheet): void {
		this.sheet = sheet;
		this.sheetOpen = true;
	}

	/** The page shows the start of the queue, so the queue goes back to its first page. */
	close(): void {
		this.sheetOpen = false;
		void this.jobs.firstQueuedPage();
	}
}
