import { LoadStatus } from '$lib/load-status';

export const SAMPLE_INTERVAL_MS = 2_000;
/** Two minutes of samples. */
export const SAMPLE_COUNT = 60;

export interface SpeedSample {
	downBps: number;
	upBps: number;
}

/** What the samples are read from: the downloads list once it has loaded. */
export interface SpeedSource {
	status: LoadStatus;
	totalSpeed: number;
	totalUpload: number;
}

/** Recent download and upload speed across every torrent, sampled on a beat for the sparklines. */
export class Throughput {
	samples = $state<SpeedSample[]>([]);

	readonly #source: SpeedSource;

	constructor(source: SpeedSource) {
		this.#source = source;
	}

	get current(): SpeedSample | undefined {
		return this.samples.at(-1);
	}

	get down(): number[] {
		return this.samples.map((sample) => sample.downBps);
	}

	get up(): number[] {
		return this.samples.map((sample) => sample.upBps);
	}

	/** Takes one sample, keeping the newest SAMPLE_COUNT. Skipped until the list has loaded. */
	record(): void {
		if (this.#source.status !== LoadStatus.READY) return;
		const sample = { downBps: this.#source.totalSpeed, upBps: this.#source.totalUpload };
		this.samples = [...this.samples, sample].slice(-SAMPLE_COUNT);
	}

	/** Samples on the beat until the returned function is called. */
	start(): () => void {
		const timer = setInterval(() => this.record(), SAMPLE_INTERVAL_MS);
		return () => clearInterval(timer);
	}
}
