import { describe, expect, it } from 'vitest';
import type { LiveHandler } from '$lib/live/live-connection';
import type { LiveMessage } from '$lib/live/protocol';
import type { DownloadProgressed, JobProgressed, PipelineRowResponse } from '$lib/sdk';
import { pipelineRow } from '$lib/testing/fixtures';
import { JobState } from '$lib/transcode/gpu-jobs';
import { LiveEventType, type LiveEvents } from './activity-source';
import { LIVE_SAMPLE_COUNT, LiveProgressStore, WorkKind } from './live-progress-store.svelte';
import { DownloadPhase, StepName, StepState, stepsNotRun } from './steps';
import { Stage } from './pipeline';

const TITLE = 'T1';
const OTHER_TITLE = 'T2';
const DOWNLOAD = 'D1';
const JOB = 'J1';
const SPEED = 12_000_000;
const OTHER_SPEED = 3_000_000;
const NANOS_PER_SECOND = 1e9;
const SECONDS_LEFT = 240;
const HALF = 0.5;
const HALF_PERCENT = 50;
const DONE = 1;
const DONE_PERCENT = 100;
const ALMOST_NOTHING = 0.08;
const ALMOST_NOTHING_PERCENT = 8;
const START = 1_000;
const STEP_MS = 2_000;

class FakeLive implements LiveEvents {
	readonly handlers = new Map<string, Set<LiveHandler>>();

	on(type: string, handler: LiveHandler): () => void {
		const handlers = this.handlers.get(type) ?? new Set<LiveHandler>();
		handlers.add(handler);
		this.handlers.set(type, handlers);
		return () => handlers.delete(handler);
	}

	onReset(): () => void {
		return () => {};
	}

	emit(type: string, data: unknown): void {
		const message: LiveMessage = { seq: 1, epoch: 'E', type, topic: '', data };
		this.handlers.get(type)?.forEach((handler) => handler(message));
	}
}

function downloadingRow(
	titleId: string,
	episodeId: string,
	downloadId = DOWNLOAD
): PipelineRowResponse {
	const steps = stepsNotRun();
	steps[StepName.DOWNLOAD].state = StepState.RUNNING;
	return pipelineRow({ titleId, episodeId, downloadId, stage: Stage.DOWNLOADING, steps });
}

function transcodingRow(titleId: string, jobId = JOB): PipelineRowResponse {
	const steps = stepsNotRun();
	steps[StepName.TRANSCODE].state = StepState.RUNNING;
	steps[StepName.TRANSCODE].jobId = jobId;
	return pipelineRow({ titleId, stage: Stage.AVAILABLE, steps });
}

function downloadProgress(download: string, speedBps: number, progress = HALF): DownloadProgressed {
	return {
		download,
		state: DownloadPhase.DOWNLOADING,
		progress,
		speedBps,
		eta: SECONDS_LEFT * NANOS_PER_SECOND,
		ratio: 0,
		uploadBps: 0
	};
}

function jobProgress(stage: JobState, progress: number): JobProgressed {
	return { job: JOB, mediaFile: 'F1', stage, progress, speed: 0, eta: 0, prefetched: false };
}

function setup() {
	const clock = { now: START, online: true };
	const store = new LiveProgressStore({ online: () => clock.online, now: () => clock.now });
	const live = new FakeLive();
	store.connect(live);
	return { clock, store, live };
}

describe('LiveProgressStore', () => {
	it('groups the episodes of one Download into one work item for the Title', () => {
		const { store } = setup();
		store.track([
			downloadingRow(TITLE, 'E1'),
			downloadingRow(TITLE, 'E2'),
			downloadingRow(TITLE, 'E3'),
			transcodingRow(OTHER_TITLE)
		]);

		const works = store.byTitle(TITLE);
		expect(works).toHaveLength(1);
		expect(works[0]).toMatchObject({
			kind: WorkKind.DOWNLOAD,
			id: DOWNLOAD,
			episodeIds: ['E1', 'E2', 'E3']
		});
		expect(store.titles).toEqual([TITLE, OTHER_TITLE]);
	});

	it('applies download progress with percent, speed and time left', () => {
		const { store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1')]);

		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));

		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)).toMatchObject({
			phaseLabel: 'Downloading',
			percent: HALF_PERCENT,
			speedBps: SPEED,
			secondsLeft: SECONDS_LEFT,
			sampledAt: START,
			stale: false
		});
	});

	it('keeps a speed of zero apart from no sample (HV-12)', () => {
		const { store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1')]);
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)?.speedBps).toBeNull();

		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, 0));
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)?.speedBps).toBe(0);
	});

	it('names each transcode phase, so a new phase at a low percent is not a restart (HA05)', () => {
		const { store, live } = setup();
		store.track([transcodingRow(TITLE)]);

		live.emit(LiveEventType.JOB_PROGRESSED, jobProgress(JobState.ENCODING, DONE));
		expect(store.get(WorkKind.JOB, JOB)).toMatchObject({
			phaseLabel: 'Encoding',
			percent: DONE_PERCENT
		});

		live.emit(LiveEventType.JOB_PROGRESSED, jobProgress(JobState.CHECKING, ALMOST_NOTHING));
		expect(store.get(WorkKind.JOB, JOB)).toMatchObject({
			phase: JobState.CHECKING,
			phaseLabel: 'Checking output',
			percent: ALMOST_NOTHING_PERCENT
		});
	});

	it('ignores progress for work no tracked row has running', () => {
		const { store, live } = setup();
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)).toBeUndefined();
	});

	it('keeps a newer live sample when the rows are read again, and drops finished work', () => {
		const { store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1')]);
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));

		store.track([downloadingRow(TITLE, 'E1')]);
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)?.speedBps).toBe(SPEED);

		store.track([]);
		expect(store.byTitle(TITLE)).toEqual([]);
	});

	it('samples the total speed of the fresh Downloads', () => {
		const { store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1'), downloadingRow(OTHER_TITLE, 'E9', 'D2')]);
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress('D2', OTHER_SPEED));

		store.sample();

		expect(store.samples).toEqual([{ at: START, downBps: SPEED + OTHER_SPEED }]);
	});

	it('takes no samples while offline: it marks one gap and the work as stale (HA07)', () => {
		const { clock, store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1')]);
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));
		store.sample();

		clock.online = false;
		for (const tick of [1, 2, 3]) {
			clock.now = START + tick * STEP_MS;
			store.sample();
		}

		expect(store.samples).toEqual([
			{ at: START, downBps: SPEED },
			{ at: START + STEP_MS, downBps: null }
		]);
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)).toMatchObject({ stale: true, sampledAt: START });
	});

	it('keeps the gap open after a reconnect until a Download reports again', () => {
		const { clock, store, live } = setup();
		store.track([downloadingRow(TITLE, 'E1')]);
		clock.online = false;
		store.sample();
		clock.online = true;
		clock.now = START + STEP_MS;
		store.sample();
		expect(store.samples).toEqual([{ at: START, downBps: null }]);

		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, downloadProgress(DOWNLOAD, SPEED));
		store.sample();
		expect(store.samples.at(-1)).toEqual({ at: START + STEP_MS, downBps: SPEED });
		expect(store.get(WorkKind.DOWNLOAD, DOWNLOAD)?.stale).toBe(false);
	});

	it('keeps only the newest samples', () => {
		const { clock, store } = setup();
		for (let tick = 0; tick <= LIVE_SAMPLE_COUNT; tick++) {
			clock.now = START + tick * STEP_MS;
			store.sample();
		}
		expect(store.samples).toHaveLength(LIVE_SAMPLE_COUNT);
		expect(store.samples[0].at).toBe(START + STEP_MS);
	});
});
