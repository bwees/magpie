import { SvelteMap } from 'svelte/reactivity';
import type { DownloadProgressed, JobProgressed, PipelineRowResponse } from '$lib/sdk';
import { nanosecondsToSeconds } from '$lib/downloads/downloads';
import { LiveEventType, type LiveEvents } from './activity-source';
import { downloadPhaseLabel, jobPhaseLabel, StepState } from './steps';

const PERCENT = 100;

function percentOf(progress: number): number {
	return Math.round(progress * PERCENT);
}

/** How often the store samples the total download speed. */
export const LIVE_SAMPLE_INTERVAL_MS = 2_000;
/** Two minutes of samples. */
export const LIVE_SAMPLE_COUNT = 60;

/** What one live work item is: a Download (one torrent, maybe many episodes) or a transcode Job. */
export enum WorkKind {
	DOWNLOAD = 'DOWNLOAD',
	JOB = 'JOB'
}

/** One Download or Job of a Title, with the episodes it covers and its newest progress. */
export interface LiveWork {
	kind: WorkKind;
	id: string;
	titleId: string;
	/** The episodes this work covers, in row order. Empty for a movie. */
	episodeIds: string[];
	/** The server's phase code, e.g. DOWNLOADING or ENCODING. */
	phase: string;
	/** The phase name to show, e.g. "Encoding" or "Checking output". */
	phaseLabel: string;
	/** 0–100 within the phase; null when no sample has arrived. */
	percent: number | null;
	/** Bytes per second for a Download; null when no sample has arrived. Zero is a real zero. */
	speedBps: number | null;
	secondsLeft: number | null;
	/** When the newest sample arrived (ms since the epoch); null before the first one. */
	sampledAt: number | null;
	/** True while the live connection is down: the values are the last sample, not current ones. */
	stale: boolean;
}

/** The total download speed at one time. A null speed marks a gap: the connection was down. */
export interface SpeedSample {
	at: number;
	downBps: number | null;
}

export interface LiveProgressOptions {
	/** Whether the live connection is open now. */
	online: () => boolean;
	now?: () => number;
}

function workKey(kind: WorkKind, id: string): string {
	return `${kind}:${id}`;
}

/** The work a row has running: its Download while it downloads, its transcode Job while that runs. */
function worksOf(row: PipelineRowResponse): LiveWork[] {
	const works: LiveWork[] = [];
	const episodeIds = row.episodeId ? [row.episodeId] : [];
	const { download, transcode } = row.steps;
	if (row.downloadId && download.state === StepState.RUNNING) {
		works.push({
			kind: WorkKind.DOWNLOAD,
			id: row.downloadId,
			titleId: row.titleId,
			episodeIds,
			phase: download.phase,
			phaseLabel: download.phase ? downloadPhaseLabel(download.phase) : '',
			percent: download.percent,
			speedBps: download.speedBps,
			secondsLeft: download.secondsLeft,
			sampledAt: null,
			stale: false
		});
	}
	if (transcode.jobId && transcode.state === StepState.RUNNING) {
		works.push({
			kind: WorkKind.JOB,
			id: transcode.jobId,
			titleId: row.titleId,
			episodeIds,
			phase: transcode.phase,
			phaseLabel: transcode.phase ? jobPhaseLabel(transcode.phase) : '',
			percent: transcode.percent,
			speedBps: null,
			secondsLeft: transcode.secondsLeft,
			sampledAt: null,
			stale: false
		});
	}
	return works;
}

/**
 * Live progress for every running Download and transcode Job, keyed by Title. Rows that share a
 * Download (a season pack) or a Job are one work item. While the live connection is down the store
 * takes no speed samples: it marks the items stale and records one gap in the speed history.
 */
export class LiveProgressStore {
	samples = $state<SpeedSample[]>([]);

	readonly #works = new SvelteMap<string, LiveWork>();
	readonly #online: () => boolean;
	readonly #now: () => number;

	constructor(options: LiveProgressOptions) {
		this.#online = options.online;
		this.#now = options.now ?? Date.now;
	}

	/** Follows the work these pipeline rows have running. Work that no row has running is dropped. */
	track(rows: PipelineRowResponse[]): void {
		const next: Record<string, LiveWork> = {};
		for (const work of rows.flatMap(worksOf)) {
			const key = workKey(work.kind, work.id);
			const grouped = next[key];
			if (grouped) {
				next[key] = { ...grouped, episodeIds: [...grouped.episodeIds, ...work.episodeIds] };
				continue;
			}
			// A live sample is newer than the values the rows were read with.
			const known = this.#works.get(key);
			next[key] = known?.sampledAt ? { ...known, episodeIds: work.episodeIds } : work;
		}
		for (const key of [...this.#works.keys()]) {
			if (!(key in next)) this.#works.delete(key);
		}
		for (const [key, work] of Object.entries(next)) this.#works.set(key, work);
	}

	/** The Title's running work: Downloads first, then Jobs. */
	byTitle(titleId: string): LiveWork[] {
		return [...this.#works.values()]
			.filter((work) => work.titleId === titleId)
			.sort((a, b) => a.kind.localeCompare(b.kind));
	}

	/** Every Title with running work, each once. */
	get titles(): string[] {
		const titles = [...this.#works.values()].map((work) => work.titleId);
		return titles.filter((title, index) => titles.indexOf(title) === index);
	}

	get(kind: WorkKind, id: string): LiveWork | undefined {
		return this.#works.get(workKey(kind, id));
	}

	/** Puts the newest live sample of the row's Download or Job into the step it runs in. */
	withLive(row: PipelineRowResponse): PipelineRowResponse {
		const sampled = (work: LiveWork | undefined) => (work?.sampledAt ? work : undefined);
		const download = sampled(
			row.downloadId ? this.get(WorkKind.DOWNLOAD, row.downloadId) : undefined
		);
		const jobId = row.steps.transcode.jobId;
		const job = sampled(jobId ? this.get(WorkKind.JOB, jobId) : undefined);
		if (!download && !job) return row;
		return {
			...row,
			steps: {
				...row.steps,
				download: download
					? {
							...row.steps.download,
							phase: download.phase,
							percent: download.percent,
							speedBps: download.speedBps,
							secondsLeft: download.secondsLeft
						}
					: row.steps.download,
				transcode: job
					? {
							...row.steps.transcode,
							phase: job.phase,
							percent: job.percent,
							secondsLeft: job.secondsLeft
						}
					: row.steps.transcode
			}
		};
	}

	/** Applies the progress events until the returned function is called. */
	connect(live: LiveEvents): () => void {
		const stops = [
			live.on(LiveEventType.DOWNLOAD_PROGRESSED, (message) =>
				this.#downloadProgressed(message.data as DownloadProgressed)
			),
			live.on(LiveEventType.JOB_PROGRESSED, (message) =>
				this.#jobProgressed(message.data as JobProgressed)
			)
		];
		return () => stops.forEach((stop) => stop());
	}

	/**
	 * Takes one speed sample: the total of every fresh Download. While offline it takes none; it marks the
	 * work stale and records a single gap instead.
	 */
	sample(): void {
		const at = this.#now();
		if (!this.#online()) {
			for (const [key, work] of this.#works) {
				if (!work.stale) this.#works.set(key, { ...work, stale: true });
			}
			this.#gap(at);
			return;
		}
		const downloads = [...this.#works.values()].filter((work) => work.kind === WorkKind.DOWNLOAD);
		const fresh = downloads.filter((work) => !work.stale && work.speedBps !== null);
		if (fresh.length === 0 && downloads.some((work) => work.stale)) {
			// Back online, but no Download has reported since: the gap goes on.
			this.#gap(at);
			return;
		}
		const downBps = fresh.reduce((total, work) => total + (work.speedBps ?? 0), 0);
		this.#push({ at, downBps });
	}

	#gap(at: number): void {
		if (this.samples.at(-1)?.downBps !== null) this.#push({ at, downBps: null });
	}

	/** Samples on the beat until the returned function is called. */
	start(): () => void {
		const timer = setInterval(() => this.sample(), LIVE_SAMPLE_INTERVAL_MS);
		return () => clearInterval(timer);
	}

	#push(sample: SpeedSample): void {
		this.samples = [...this.samples, sample].slice(-LIVE_SAMPLE_COUNT);
	}

	#downloadProgressed(progress: DownloadProgressed): void {
		const key = workKey(WorkKind.DOWNLOAD, progress.download);
		const work = this.#works.get(key);
		if (!work) return;
		this.#works.set(key, {
			...work,
			phase: progress.state,
			phaseLabel: downloadPhaseLabel(progress.state),
			percent: percentOf(progress.progress),
			speedBps: progress.speedBps,
			secondsLeft: nanosecondsToSeconds(progress.eta),
			sampledAt: this.#now(),
			stale: false
		});
	}

	#jobProgressed(progress: JobProgressed): void {
		const key = workKey(WorkKind.JOB, progress.job);
		const work = this.#works.get(key);
		if (!work) return;
		this.#works.set(key, {
			...work,
			phase: progress.stage,
			phaseLabel: jobPhaseLabel(progress.stage),
			percent: percentOf(progress.progress),
			secondsLeft: nanosecondsToSeconds(progress.eta),
			sampledAt: this.#now(),
			stale: false
		});
	}
}
