import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LoadStatus } from '$lib/load-status';
import {
	SAMPLE_COUNT,
	SAMPLE_INTERVAL_MS,
	Throughput,
	type SpeedSource
} from './throughput.svelte';

const MIB = 1024 ** 2;

function source(change: Partial<SpeedSource> = {}): SpeedSource {
	return { status: LoadStatus.READY, totalSpeed: 4 * MIB, totalUpload: MIB, ...change };
}

describe('Throughput', () => {
	beforeEach(() => vi.useFakeTimers());
	afterEach(() => vi.useRealTimers());

	it('samples download and upload speed on the beat until stopped', () => {
		const speeds = source();
		const throughput = new Throughput(speeds);
		const stop = throughput.start();

		vi.advanceTimersByTime(SAMPLE_INTERVAL_MS);
		speeds.totalSpeed = 2 * MIB;
		vi.advanceTimersByTime(SAMPLE_INTERVAL_MS);
		stop();
		vi.advanceTimersByTime(SAMPLE_INTERVAL_MS);

		expect(throughput.down).toEqual([4 * MIB, 2 * MIB]);
		expect(throughput.up).toEqual([MIB, MIB]);
		expect(throughput.current).toEqual({ downBps: 2 * MIB, upBps: MIB });
	});

	it('waits for the downloads list before sampling', () => {
		const speeds = source({ status: LoadStatus.LOADING });
		const throughput = new Throughput(speeds);

		throughput.record();
		expect(throughput.current).toBeUndefined();

		speeds.status = LoadStatus.READY;
		throughput.record();
		expect(throughput.samples).toHaveLength(1);
	});

	it('keeps only the newest samples', () => {
		const speeds = source();
		const throughput = new Throughput(speeds);

		for (let second = 0; second <= SAMPLE_COUNT; second++) {
			speeds.totalSpeed = second;
			throughput.record();
		}

		expect(throughput.samples).toHaveLength(SAMPLE_COUNT);
		expect(throughput.down[0]).toBe(1);
		expect(throughput.current?.downBps).toBe(SAMPLE_COUNT);
	});
});
