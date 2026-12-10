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
		expect(throughput.current).toMatchObject({ downBps: 2 * MIB, upBps: MIB });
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

	it('records one gap while offline, not the old speeds, and keeps the last sample time (HA07)', () => {
		let online = true;
		let now = 0;
		const speeds = source();
		const throughput = new Throughput(speeds, { online: () => online, now: () => now });

		throughput.record();
		const lastSampleAt = now;
		online = false;
		for (let beat = 1; beat <= 3; beat++) {
			now = beat * SAMPLE_INTERVAL_MS;
			throughput.record();
		}

		expect(throughput.down).toEqual([4 * MIB, null]);
		expect(throughput.paused).toBe(true);
		expect(throughput.lastSampleAt).toBe(lastSampleAt);
		expect(throughput.current).toBeUndefined();

		online = true;
		throughput.record();
		expect(throughput.down).toEqual([4 * MIB, null, 4 * MIB]);
		expect(throughput.paused).toBe(false);
	});

	it('names the peak and the period the samples cover', () => {
		let now = 0;
		const speeds = source();
		const throughput = new Throughput(speeds, { now: () => now });
		throughput.record();
		speeds.totalSpeed = 9 * MIB;
		now = 7 * SAMPLE_INTERVAL_MS;
		throughput.record();

		expect(throughput.peakDown).toBe(9 * MIB);
		expect(throughput.periodSeconds).toBe((7 * SAMPLE_INTERVAL_MS) / 1000);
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
