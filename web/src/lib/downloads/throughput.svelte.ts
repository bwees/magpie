import { LoadStatus } from '$lib/load-status';

export const SAMPLE_INTERVAL_MS = 2_000;
/** Two minutes of samples. */
export const SAMPLE_COUNT = 60;
const MS_PER_SECOND = 1_000;

/** Speeds at one time. Null speeds mark a gap: the live connection was down, so no value is known. */
export interface SpeedSample {
	at: number;
	downBps: number | null;
	upBps: number | null;
}

/** What the samples are read from: the downloads list once it has loaded. */
export interface SpeedSource {
	status: LoadStatus;
	totalSpeed: number;
	totalUpload: number;
}

export interface ThroughputOptions {
	/** Whether the live connection is open now. The list holds old speeds while it is down. */
	online?: () => boolean;
	now?: () => number;
}

function known(values: (number | null)[]): number[] {
	return values.filter((value) => value !== null);
}

/** Recent download and upload speed across every torrent, sampled on a beat for the sparklines. */
export class Throughput {
	samples = $state<SpeedSample[]>([]);

	readonly #source: SpeedSource;
	readonly #online: () => boolean;
	readonly #now: () => number;

	constructor(source: SpeedSource, options: ThroughputOptions = {}) {
		this.#source = source;
		this.#online = options.online ?? (() => true);
		this.#now = options.now ?? Date.now;
	}

	/** The newest sample, or undefined during a gap: the speeds of a gap are not known. */
	get current(): SpeedSample | undefined {
		const last = this.samples.at(-1);
		return last?.downBps === null ? undefined : last;
	}

	/** True while the connection is down and the samples stop. */
	get paused(): boolean {
		return this.samples.at(-1)?.downBps === null;
	}

	/** When the newest real sample was taken, for "last updated" during a gap. */
	get lastSampleAt(): number | undefined {
		return this.samples.findLast((sample) => sample.downBps !== null)?.at;
	}

	get down(): (number | null)[] {
		return this.samples.map((sample) => sample.downBps);
	}

	get up(): (number | null)[] {
		return this.samples.map((sample) => sample.upBps);
	}

	get peakDown(): number {
		return Math.max(0, ...known(this.down));
	}

	get peakUp(): number {
		return Math.max(0, ...known(this.up));
	}

	/** The time from the first sample to the newest one. */
	get periodSeconds(): number {
		const first = this.samples.at(0);
		const last = this.samples.at(-1);
		return first && last ? Math.round((last.at - first.at) / MS_PER_SECOND) : 0;
	}

	/**
	 * Takes one sample, keeping the newest SAMPLE_COUNT. Skipped until the list has loaded. While
	 * offline it records one gap in place of the old speeds the list still holds.
	 */
	record(): void {
		if (this.#source.status !== LoadStatus.READY) return;
		const at = this.#now();
		if (!this.#online()) {
			if (!this.paused && this.samples.length > 0) this.#push({ at, downBps: null, upBps: null });
			return;
		}
		this.#push({ at, downBps: this.#source.totalSpeed, upBps: this.#source.totalUpload });
	}

	#push(sample: SpeedSample): void {
		this.samples = [...this.samples, sample].slice(-SAMPLE_COUNT);
	}

	/** Samples on the beat until the returned function is called. */
	start(): () => void {
		const timer = setInterval(() => this.record(), SAMPLE_INTERVAL_MS);
		return () => clearInterval(timer);
	}
}
