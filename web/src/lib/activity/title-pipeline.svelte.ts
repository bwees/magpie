import type { PipelineRowResponse, ProjectionUpdated } from '$lib/sdk';
import { DataBlock } from '$lib/data-block.svelte';
import {
	episodeStatus,
	isWatchable,
	titleStatus,
	type EpisodeFacts,
	type EpisodeStatus,
	type TitleStatus
} from '$lib/catalog/title-status';
import { LiveEventType, Projection, type ActivitySource, type LiveEvents } from './activity-source';
import { LiveProgressStore } from './live-progress-store.svelte';

/** One title's pipeline rows with their live progress: the fact strip and the episode status icons. */
export class TitlePipeline {
	readonly titleId: string;
	readonly #source: ActivitySource;
	readonly #live = new LiveProgressStore({ online: () => true });
	readonly block = new DataBlock<PipelineRowResponse[]>({
		fetch: async () => {
			const rows = await this.#source.pipeline(this.titleId);
			this.#live.track(rows);
			return rows;
		},
		initial: [],
		isEmpty: (rows) => rows.length === 0,
		failure: 'Could not load the pipeline.'
	});

	/** The rows with the newest live progress in their running steps. */
	liveRows: PipelineRowResponse[] = $derived(
		this.block.data.map((row) => this.#live.withLive(row))
	);
	/** A series' rows by episode ID. */
	readonly #byEpisode: Record<string, PipelineRowResponse> = $derived(
		Object.fromEntries(
			this.liveRows.flatMap((row) => (row.episodeId ? [[row.episodeId, row]] : []))
		)
	);
	titleStatus: TitleStatus = $derived(titleStatus(this.liveRows));
	/** How many episodes play now, for the series chip. */
	watchableCount: number = $derived(
		this.liveRows.filter((row) => row.episodeId && isWatchable(row)).length
	);

	constructor(titleId: string, source: ActivitySource) {
		this.titleId = titleId;
		this.#source = source;
	}

	/** The episode's row, or the movie's row when episodeId is undefined. */
	row(episodeId?: string): PipelineRowResponse | undefined {
		if (episodeId === undefined) return this.liveRows.find((row) => !row.episodeId);
		return this.#byEpisode[episodeId];
	}

	episodeStatus(episodeId: string, facts: EpisodeFacts): EpisodeStatus {
		return episodeStatus(this.#byEpisode[episodeId], facts);
	}

	load(): Promise<void> {
		return this.block.load();
	}

	/** Follows the live socket until the returned function is called. */
	connect(live: LiveEvents): () => void {
		const unsubscribers = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				const update = message.data as ProjectionUpdated;
				if (update.projection === Projection.PIPELINE && update.title === this.titleId) {
					void this.block.refresh();
				}
			}),
			this.#live.connect(live),
			live.onReset(() => void this.block.refresh())
		];
		return () => unsubscribers.forEach((unsubscribe) => unsubscribe());
	}
}
