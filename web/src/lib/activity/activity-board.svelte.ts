import type { AgentResponse, HistoryEntryResponse, ImportResponse } from '$lib/sdk';
import { SvelteSet } from 'svelte/reactivity';
import { StatusTone } from '$lib/components/status';
import { plural } from '$lib/format';
import type { ImportActions } from './problems-inbox.svelte';
import { groupRuns, type Run } from './run-log';
import { BlocklistManager } from '$lib/downloads/blocklist-manager.svelte';
import { DownloadsManager } from '$lib/downloads/downloads-manager.svelte';
import { Throughput } from '$lib/downloads/throughput.svelte';
import { ImportsManager } from '$lib/library/imports-manager.svelte';
import { LoadStatus } from '$lib/load-status';
import { AgentsManager, LoadState as AgentsLoad } from '$lib/transcode/agents-manager.svelte';
import { GpuJobsManager } from '$lib/transcode/gpu-jobs-manager.svelte';
import { SLOT_STATES } from '$lib/transcode/gpu-jobs';
import { SDK_SOURCE, type ActivitySource, type LiveEvents } from './activity-source';
import { ActivityHistory } from './activity-history.svelte';

/** The panels that slide over the board. */
export enum ActivitySheet {
	BLOCKLIST = 'BLOCKLIST',
	QUEUE = 'QUEUE'
}

/** Recent on the Activity page shows this many runs. The rest are on the History page. */
export const RECENT_RUNS = 5;

export interface LiveCount {
	label: string;
	tone: StatusTone;
}

export interface BoardParts {
	downloads: DownloadsManager;
	imports: ImportsManager;
	jobs: GpuJobsManager;
	agents: AgentsManager;
	blocklist: BlocklistManager;
	history: ActivityHistory;
}

function sdkParts(source: ActivitySource): BoardParts {
	return {
		downloads: new DownloadsManager(),
		imports: new ImportsManager(),
		jobs: new GpuJobsManager(),
		agents: new AgentsManager(),
		blocklist: new BlocklistManager(),
		history: new ActivityHistory(source)
	};
}

/**
 * The Activity page: what is downloading, importing and running on agents, with what needs you on top.
 * File managers see only their downloads.
 */
export class ActivityBoard {
	readonly admin: boolean;
	readonly downloads: DownloadsManager;
	readonly imports: ImportsManager;
	readonly jobs: GpuJobsManager;
	readonly agents: AgentsManager;
	readonly blocklist: BlocklistManager;
	readonly history: ActivityHistory;
	readonly throughput: Throughput;

	/** Kept after closing, so the panel keeps its content while it slides out. */
	sheet = $state<ActivitySheet | undefined>();
	sheetOpen = $state(false);
	#online: () => boolean = () => true;

	constructor(admin: boolean, parts: BoardParts = sdkParts(SDK_SOURCE)) {
		this.admin = admin;
		this.downloads = parts.downloads;
		this.imports = parts.imports;
		this.jobs = parts.jobs;
		this.agents = parts.agents;
		this.blocklist = parts.blocklist;
		this.history = parts.history;
		this.throughput = new Throughput(this.downloads, { online: () => this.#online() });
	}

	/**
	 * Loads what the user may see and follows it until the returned function is called. online says
	 * whether the live connection is open; the speed charts stop while it is not.
	 */
	start(live: LiveEvents, online: () => boolean = () => true): () => void {
		this.#online = online;
		void this.downloads.load().then(() => this.throughput.record());
		const stops = [this.downloads.watch(live), this.throughput.start()];
		if (this.admin) {
			void Promise.all([
				this.imports.load(),
				this.jobs.load(),
				this.agents.load(),
				this.blocklist.load(),
				this.history.feed.load()
			]);
			stops.push(
				this.imports.watch(live),
				this.jobs.watch(live),
				this.agents.watch(live),
				this.blocklist.watch(live),
				this.history.connect(live)
			);
		}
		return () => stops.forEach((stop) => stop());
	}

	/** "Needs you" runs Map files and Remove & blocklist here, because this page holds the imports. */
	readonly importActions: ImportActions = {
		mapFiles: (download) => {
			const imp = this.#importOf(download);
			if (imp) this.imports.openMapping(imp);
		},
		removeAndBlocklist: (download) => {
			const imp = this.#importOf(download);
			if (imp) this.imports.askRemove(imp);
		}
	};

	#importOf(download: string): ImportResponse | undefined {
		return this.imports.imports.find((imp) => imp.download === download);
	}

	/** Runs whose steps are open in Recent. */
	readonly openRuns = new SvelteSet<string>();

	get recent(): Run<HistoryEntryResponse>[] {
		return groupRuns(this.history.feed.entries).slice(0, RECENT_RUNS);
	}

	toggleRun(key: string): void {
		if (this.openRuns.has(key)) this.openRuns.delete(key);
		else this.openRuns.add(key);
	}

	/** The server counts only healthy GPUs, each at its own limit, as the scheduler does. */
	usableSlots(agent: AgentResponse): number {
		return agent.usableSlots;
	}

	/** Prefetched jobs download ahead without a slot, as the scheduler counts them. */
	busySlots(agent: AgentResponse): number {
		return this.jobs.jobs.filter(
			(job) => job.agent === agent.id && !job.prefetched && SLOT_STATES.includes(job.state)
		).length;
	}

	/**
	 * "Live now" on top of the page. Empty when nothing downloads or runs on a GPU, and undefined
	 * until the counts load.
	 */
	get liveNow(): LiveCount[] | undefined {
		const loaded =
			this.downloads.status === LoadStatus.READY &&
			this.jobs.status === LoadStatus.READY &&
			this.agents.loadState === AgentsLoad.READY;
		if (!loaded) return undefined;
		const downloading = this.downloads.active.length;
		const running = this.jobs.running.length;
		if (downloading + running === 0) return [];
		const online = this.agents.agents.filter((agent) => agent.online).length;
		return [
			{ label: `${downloading} downloading`, tone: StatusTone.ACQUIRING },
			{ label: plural(running, 'GPU job', 'GPU jobs'), tone: StatusTone.PROCESSING },
			{ label: `${plural(online, 'agent', 'agents')} online`, tone: StatusTone.DONE }
		];
	}

	open(sheet: ActivitySheet): void {
		this.sheet = sheet;
		this.sheetOpen = true;
	}

	close(): void {
		this.sheetOpen = false;
	}
}
