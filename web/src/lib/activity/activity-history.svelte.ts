import type { HistoryEntryResponse, ProjectionUpdated } from '$lib/sdk';
import { LiveEventType, Projection, type ActivitySource, type LiveEvents } from './activity-source';
import { PagedFeed } from './paged-feed.svelte';

/** Activity → History: the global feed. */
export class ActivityHistory {
	readonly feed: PagedFeed<HistoryEntryResponse>;

	constructor(source: ActivitySource) {
		this.feed = new PagedFeed((before) => source.history(undefined, before));
	}

	connect(live: LiveEvents): () => void {
		const unsubscribers = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				if ((message.data as ProjectionUpdated).projection === Projection.HISTORY) {
					void this.feed.refresh();
				}
			}),
			live.onReset(() => void this.feed.refresh())
		];
		return () => unsubscribers.forEach((unsubscribe) => unsubscribe());
	}
}
