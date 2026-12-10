import { apiErrorMessage, type PipelineRowResponse, type ProjectionUpdated } from '$lib/sdk';
import {
	episodeStatus,
	isWatchable,
	titleStatus,
	type EpisodeFacts,
	type EpisodeStatus,
	type TitleStatus
} from '$lib/catalog/title-status';
import {
	LiveEventType,
	LoadStatus,
	Projection,
	type ActivitySource,
	type LiveEvents
} from './activity-source';
import { LiveProgressStore, WorkKind, type LiveWork } from './live-progress-store.svelte';

/** Puts the newest live sample of a Download or Job into the step it runs in. */
function withLive(row: PipelineRowResponse, live: LiveProgressStore): PipelineRowResponse {
	const download = row.downloadId ? live.get(WorkKind.DOWNLOAD, row.downloadId) : undefined;
	const jobId = row.steps.transcode.jobId;
	const job = jobId ? live.get(WorkKind.JOB, jobId) : undefined;
	if (!download?.sampledAt && !job?.sampledAt) return row;
	const sampled = (work: LiveWork | undefined) => (work?.sampledAt ? work : undefined);
	const liveDownload = sampled(download);
	const liveJob = sampled(job);
	return {
		...row,
		steps: {
			...row.steps,
			download: liveDownload
				? {
						...row.steps.download,
						phase: liveDownload.phase,
						percent: liveDownload.percent,
						speedBps: liveDownload.speedBps,
						secondsLeft: liveDownload.secondsLeft
					}
				: row.steps.download,
			transcode: liveJob
				? {
						...row.steps.transcode,
						phase: liveJob.phase,
						percent: liveJob.percent,
						secondsLeft: liveJob.secondsLeft
					}
				: row.steps.transcode
		}
	};
}

/** One title's pipeline rows with their live progress: the fact strip and the episode status icons. */
export class TitlePipeline {
	rows = $state<PipelineRowResponse[]>([]);
	status = $state(LoadStatus.LOADING);
	error = $state('');

	readonly titleId: string;
	readonly #source: ActivitySource;
	readonly #live = new LiveProgressStore({ online: () => true });
	#latest: Promise<PipelineRowResponse[]> | undefined;

	/** The rows with the newest live progress in their running steps. */
	liveRows: PipelineRowResponse[] = $derived(this.rows.map((row) => withLive(row, this.#live)));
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

	get empty(): boolean {
		return this.status === LoadStatus.READY && this.rows.length === 0;
	}

	/** The episode's row, or the movie's row when episodeId is undefined. */
	row(episodeId?: string): PipelineRowResponse | undefined {
		if (episodeId === undefined) return this.liveRows.find((row) => !row.episodeId);
		return this.#byEpisode[episodeId];
	}

	episodeStatus(episodeId: string, facts: EpisodeFacts): EpisodeStatus {
		return episodeStatus(this.#byEpisode[episodeId], facts);
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		await this.refresh();
	}

	retry(): Promise<void> {
		return this.load();
	}

	async refresh(): Promise<void> {
		const request = this.#source.pipeline(this.titleId);
		this.#latest = request;
		try {
			const rows = await request;
			if (this.#latest !== request) return;
			this.rows = rows;
			this.#live.track(rows);
			this.error = '';
			this.status = LoadStatus.READY;
		} catch (error) {
			if (this.#latest !== request) return;
			this.error = apiErrorMessage(error);
			if (this.status === LoadStatus.LOADING || this.rows.length === 0) {
				this.status = LoadStatus.ERROR;
			}
		}
	}

	/** Follows the live socket until the returned function is called. */
	connect(live: LiveEvents): () => void {
		const unsubscribers = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				const update = message.data as ProjectionUpdated;
				if (update.projection === Projection.PIPELINE && update.title === this.titleId) {
					void this.refresh();
				}
			}),
			this.#live.connect(live),
			live.onReset(() => void this.refresh())
		];
		return () => unsubscribers.forEach((unsubscribe) => unsubscribe());
	}
}
