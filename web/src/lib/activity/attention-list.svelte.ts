import type { AttentionItemResponse } from '$lib/sdk';
import { DataBlock } from '$lib/data-block.svelte';
import { isProblem, needsYou } from './attention';
import { LiveEventType, type LiveEvents } from './activity-source';
import { SDK_FEEDS, type ActivityFeeds } from './feeds';

/** An item moves from Watching to Needs you, or a snooze ends, with no event, so the list refetches this often. */
export const ATTENTION_REFRESH_MS = 60_000;

/** The open attention items: Home's "Needs you" and the Home badge. Admins only. */
export class AttentionList {
	readonly block: DataBlock<AttentionItemResponse[]>;

	constructor(feeds: ActivityFeeds = SDK_FEEDS) {
		this.block = new DataBlock({
			fetch: () => feeds.attention(),
			initial: [],
			isEmpty: (items) => items.length === 0,
			failure: 'Could not load what needs you.'
		});
	}

	get items(): AttentionItemResponse[] {
		return this.block.data;
	}

	/** The problems in "Needs you": the red count on Home and in the nav. Requests and Watching items do not count. */
	get count(): number {
		return this.items.filter((item) => isProblem(item) && needsYou(item)).length;
	}

	load(): Promise<void> {
		return this.block.load();
	}

	/** Follows AttentionChanged and the refresh beat until the returned function is called. */
	watch(live: LiveEvents): () => void {
		const refresh = () => void this.block.refresh();
		const stops = [live.on(LiveEventType.ATTENTION_CHANGED, refresh), live.onReset(refresh)];
		const timer = setInterval(refresh, ATTENTION_REFRESH_MS);
		return () => {
			clearInterval(timer);
			stops.forEach((stop) => stop());
		};
	}
}
