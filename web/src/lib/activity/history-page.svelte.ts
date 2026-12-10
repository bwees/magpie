import { SvelteSet } from 'svelte/reactivity';
import { getHistory, type HistoryEntryResponse, type ProjectionUpdated } from '$lib/sdk';
import { LiveEventType, PAGE_SIZE, Projection, type LiveEvents } from './activity-source';
import { HistoryCategory } from './event-kinds';
import type { HistoryQuery } from './history-query';
import { PagedFeed } from './paged-feed.svelte';
import { groupDays, groupRuns, type LogDay, type Run } from './run-log';

export interface HistoryRequest {
	category?: string;
	q?: string;
	before?: string;
}

/** Where the History page reads. The SDK in the app, a fake in tests. */
export interface HistorySource {
	history(request: HistoryRequest): Promise<HistoryEntryResponse[]>;
}

export const SDK_HISTORY: HistorySource = {
	history: (request) => getHistory({ ...request, limit: PAGE_SIZE })
};

/** /activity/history: the log as runs under day headers, with a title search and category chips. */
export class HistoryPage {
	category = $state(HistoryCategory.ALL);
	searchText = $state('');
	feed = $state() as PagedFeed<HistoryEntryResponse>;
	/** Runs whose steps are open. */
	readonly open = new SvelteSet<string>();

	readonly #source: HistorySource;

	constructor(source: HistorySource, query: HistoryQuery) {
		this.#source = source;
		this.category = query.category;
		this.searchText = query.search;
		this.feed = this.#feed();
	}

	get query(): HistoryQuery {
		return { category: this.category, search: this.searchText };
	}

	get runs(): Run<HistoryEntryResponse>[] {
		return groupRuns(this.feed.entries);
	}

	days(now = Date.now()): LogDay<HistoryEntryResponse>[] {
		return groupDays(this.runs, now);
	}

	load(): Promise<void> {
		return this.feed.load();
	}

	setCategory(category: HistoryCategory): Promise<void> {
		this.category = category;
		return this.#reload();
	}

	search(text: string): Promise<void> {
		this.searchText = text.trim();
		return this.#reload();
	}

	toggle(key: string): void {
		if (this.open.has(key)) this.open.delete(key);
		else this.open.add(key);
	}

	isOpen(key: string): boolean {
		return this.open.has(key);
	}

	connect(live: LiveEvents): () => void {
		const stops = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				if ((message.data as ProjectionUpdated).projection === Projection.HISTORY) {
					void this.feed.refresh();
				}
			}),
			live.onReset(() => void this.feed.refresh())
		];
		return () => stops.forEach((stop) => stop());
	}

	#reload(): Promise<void> {
		this.open.clear();
		this.feed = this.#feed();
		return this.feed.load();
	}

	#feed(): PagedFeed<HistoryEntryResponse> {
		const category = this.category === HistoryCategory.ALL ? undefined : this.category;
		const q = this.searchText || undefined;
		return new PagedFeed((before) => this.#source.history({ category, q, before }));
	}
}
