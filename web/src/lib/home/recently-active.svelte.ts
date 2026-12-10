import type { PipelineRowResponse, ProjectionUpdated } from '$lib/sdk';
import { DataBlock } from '$lib/data-block.svelte';
import { LiveEventType, Projection, type LiveEvents } from '$lib/activity/activity-source';
import { SDK_FEEDS, type ActivityFeeds } from '$lib/activity/feeds';
import { LiveProgressStore } from '$lib/activity/live-progress-store.svelte';
import { movieStatus, type PosterStatus } from '$lib/catalog/library-status';
import type { TitleDirectory } from '$lib/catalog/title-directory.svelte';

/** Home's "Recently active" grid: the order and stages from Activity, names and posters from Catalog. */
export class RecentlyActive {
	readonly block: DataBlock<PipelineRowResponse[]>;
	readonly directory: TitleDirectory;
	readonly #live = new LiveProgressStore({ online: () => true });

	constructor(directory: TitleDirectory, feeds: ActivityFeeds = SDK_FEEDS) {
		this.directory = directory;
		this.block = new DataBlock({
			fetch: async () => {
				const rows = await feeds.recent();
				await directory.ensure(rows.map((row) => row.titleId));
				this.#live.track(rows);
				return rows;
			},
			initial: [],
			isEmpty: (rows) => rows.length === 0,
			failure: 'Could not load recent activity.'
		});
	}

	get rows(): PipelineRowResponse[] {
		return this.block.data;
	}

	/** The row's poster status, with the newest live progress. */
	status(row: PipelineRowResponse): PosterStatus {
		return movieStatus(this.#live.withLive(row), false);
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
			this.#live.connect(live),
			live.onReset(() => void this.block.refresh())
		];
		return () => stops.forEach((stop) => stop());
	}
}
