import type { AgentResponse, HistoryEntryResponse } from '$lib/sdk';
import { BlocklistManager } from '$lib/downloads/blocklist-manager.svelte';
import { DownloadsManager } from '$lib/downloads/downloads-manager.svelte';
import { Throughput } from '$lib/downloads/throughput.svelte';
import { ImportsManager } from '$lib/library/imports-manager.svelte';
import { AgentsManager } from '$lib/transcode/agents-manager.svelte';
import { GpuJobsManager } from '$lib/transcode/gpu-jobs-manager.svelte';
import { SLOT_STATES } from '$lib/transcode/gpu-jobs';
import { SDK_SOURCE, type ActivitySource, type LiveEvents } from './activity-source';
import { ActivityHistory } from './activity-history.svelte';

/** The panels that slide over the board. */
export enum ActivitySheet {
	HISTORY = 'HISTORY',
	BLOCKLIST = 'BLOCKLIST',
	QUEUE = 'QUEUE'
}

export const RECENT_ENTRIES = 5;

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

	constructor(admin: boolean, parts: BoardParts = sdkParts(SDK_SOURCE)) {
		this.admin = admin;
		this.downloads = parts.downloads;
		this.imports = parts.imports;
		this.jobs = parts.jobs;
		this.agents = parts.agents;
		this.blocklist = parts.blocklist;
		this.history = parts.history;
		this.throughput = new Throughput(this.downloads);
	}

	/** Loads what the user may see and follows it until the returned function is called. */
	start(live: LiveEvents): () => void {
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

	/** Stopped imports, failed jobs, and one row for files no agent can encode yet. */
	get needsYouCount(): number {
		const waiting = this.jobs.waitingForAgent > 0 ? 1 : 0;
		return this.imports.count + this.jobs.failed.length + waiting;
	}

	get recent(): HistoryEntryResponse[] {
		return this.history.feed.entries.slice(0, RECENT_ENTRIES);
	}

	totalSlots(agent: AgentResponse): number {
		return agent.devices.reduce((total, device) => total + device.slots, 0);
	}

	/** Prefetched jobs download ahead without a slot, as the scheduler counts them. */
	busySlots(agent: AgentResponse): number {
		return this.jobs.jobs.filter(
			(job) => job.agent === agent.id && !job.prefetched && SLOT_STATES.includes(job.state)
		).length;
	}

	open(sheet: ActivitySheet): void {
		this.sheet = sheet;
		this.sheetOpen = true;
	}

	close(): void {
		this.sheetOpen = false;
	}
}
