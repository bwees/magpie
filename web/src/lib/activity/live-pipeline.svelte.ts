import type { PipelineRowResponse, ProjectionUpdated } from '$lib/sdk';
import { DataBlock } from '$lib/data-block.svelte';
import { LiveEventType, Projection, type LiveEvents } from './activity-source';
import { SDK_FEEDS, type ActivityFeeds } from './feeds';
import { liveTitles, type LiveTitle } from './live-now';
import { LiveProgressStore } from './live-progress-store.svelte';

/**
 * Rows on the move: Home's "Live now" and the Activity badge. Stage changes refetch the list; the live
 * progress store follows each running Download and Job from the progress events, without a refetch.
 */
export class LivePipeline {
	readonly block: DataBlock<PipelineRowResponse[]>;
	readonly store: LiveProgressStore;
	#online: () => boolean = () => true;

	constructor(feeds: ActivityFeeds = SDK_FEEDS) {
		this.block = new DataBlock({
			fetch: async () => {
				const rows = await feeds.active();
				this.store.track(rows);
				return rows;
			},
			initial: [],
			isEmpty: (rows) => rows.length === 0,
			failure: 'Could not load what is running.'
		});
		this.store = new LiveProgressStore({ online: () => this.#online() });
	}

	get rows(): PipelineRowResponse[] {
		return this.block.data;
	}

	/** One entry per title, with how many of its episodes have work in progress. */
	get titles(): LiveTitle[] {
		return liveTitles(this.block.data, (titleId) => this.store.byTitle(titleId));
	}

	/** The titles with work in progress, searches included. */
	get count(): number {
		return this.titles.length;
	}

	load(): Promise<void> {
		return this.block.load();
	}

	watch(live: LiveEvents): () => void {
		const stops = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				if ((message.data as ProjectionUpdated).projection === Projection.PIPELINE) {
					void this.block.refresh();
				}
			}),
			this.store.connect(live),
			live.onReset(() => void this.block.refresh())
		];
		return () => stops.forEach((stop) => stop());
	}

	/** Samples the live values on the beat, and marks them stale while online returns false. */
	followConnection(online: () => boolean): () => void {
		this.#online = online;
		const stop = this.store.start();
		return () => {
			stop();
			this.#online = () => true;
		};
	}
}
