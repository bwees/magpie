import { describe, expect, it } from 'vitest';
import { Stage } from '$lib/activity/pipeline';
import { StepName, StepState, stepsNotRun } from '$lib/activity/steps';
import { StatusStage } from '$lib/components/status';
import type { PipelineRowResponse, PipelineStepResponse } from '$lib/sdk';
import { pipelineRow } from '$lib/testing/fixtures';
import {
	episodeStatus,
	seasonStatus,
	sharedRelease,
	stepDetails,
	titleStatus,
	type EpisodeFacts
} from './title-status';

const AIRED: EpisodeFacts = { released: true, monitored: true };

function withSteps(
	steps: Partial<Record<StepName, Partial<PipelineStepResponse>>>,
	overrides: Partial<PipelineRowResponse> = {}
): PipelineRowResponse {
	const all = stepsNotRun();
	for (const [name, step] of Object.entries(steps)) {
		all[name as StepName] = { ...all[name as StepName], ...step };
	}
	return pipelineRow({ steps: all, ...overrides });
}

const DONE = { state: StepState.DONE };
const RUNNING = { state: StepState.RUNNING };
const available = (overrides: Partial<PipelineRowResponse> = {}) =>
	withSteps(
		{ download: DONE, import: DONE, subtitles: DONE, transcode: DONE },
		{ stage: Stage.AVAILABLE, ...overrides }
	);

describe('episodeStatus', () => {
	it('shows a finished episode as available', () => {
		expect(episodeStatus(available(), AIRED)).toMatchObject({
			stage: StatusStage.AVAILABLE,
			label: 'Available',
			watchable: true
		});
	});

	it('shows a download in blue with its percent', () => {
		const row = withSteps(
			{ download: { state: StepState.RUNNING, percent: 42 } },
			{ stage: Stage.DOWNLOADING }
		);
		expect(episodeStatus(row, AIRED)).toMatchObject({
			stage: StatusStage.DOWNLOADING,
			label: 'Downloading 42%',
			watchable: false
		});
	});

	it('shows an import in blue', () => {
		const row = withSteps({ download: DONE, import: RUNNING }, { stage: Stage.IMPORTING });
		expect(episodeStatus(row, AIRED).stage).toBe(StatusStage.IMPORTING);
	});

	it('shows a watchable episode with a running transcode as processing, with the named phase', () => {
		const row = available({
			steps: {
				...available().steps,
				transcode: {
					...stepsNotRun().transcode,
					state: StepState.RUNNING,
					phase: 'ENCODING',
					percent: 41
				}
			}
		});
		expect(episodeStatus(row, AIRED)).toMatchObject({
			stage: StatusStage.PROCESSING,
			label: 'Encoding 41%',
			watchable: true
		});
	});

	it('shows a failed subtitle step on an available episode (LB08)', () => {
		const row = available({
			steps: {
				...available().steps,
				subtitles: {
					...stepsNotRun().subtitles,
					state: StepState.FAILED,
					reason: 'No subtitles for es'
				}
			}
		});
		expect(episodeStatus(row, AIRED)).toMatchObject({
			stage: StatusStage.FAILED,
			label: 'Subtitles failed'
		});
	});

	it('shows a failed transcode on an available episode (LB08)', () => {
		const row = available({
			steps: {
				...available().steps,
				transcode: { ...stepsNotRun().transcode, state: StepState.FAILED }
			}
		});
		expect(episodeStatus(row, AIRED).label).toBe('Transcode failed');
	});

	it('shows a failed search from the row when no step failed', () => {
		const row = pipelineRow({
			stage: Stage.SEARCHING,
			failed: true,
			detail: 'No release met the profile'
		});
		expect(episodeStatus(row, AIRED)).toMatchObject({
			stage: StatusStage.FAILED,
			label: 'No release met the profile'
		});
	});

	it('shows queued work after the import as waiting', () => {
		const row = available({
			steps: {
				...available().steps,
				transcode: { ...stepsNotRun().transcode, state: StepState.QUEUED }
			}
		});
		expect(episodeStatus(row, AIRED)).toMatchObject({
			stage: StatusStage.MISSING,
			label: 'Waiting for transcode',
			watchable: true
		});
	});

	it('names episodes with no row by why they have none', () => {
		expect(episodeStatus(undefined, AIRED).label).toBe('Missing');
		expect(episodeStatus(undefined, { released: false, monitored: true }).label).toBe('Not aired');
		expect(episodeStatus(undefined, { released: true, monitored: false }).label).toBe(
			'Not monitored'
		);
	});

	it('takes the wanted flag from the server row (HA12)', () => {
		const row = pipelineRow({ stage: Stage.REQUESTED, wanted: false });
		expect(episodeStatus(row, AIRED)).toMatchObject({ wanted: false, label: 'Not monitored' });
	});
});

describe('seasonStatus', () => {
	it('counts watchable episodes and gives a failure priority', () => {
		const statuses = [
			episodeStatus(available(), AIRED),
			episodeStatus(withSteps({ download: RUNNING }, { stage: Stage.DOWNLOADING }), AIRED),
			episodeStatus(
				available({
					steps: {
						...available().steps,
						subtitles: { ...stepsNotRun().subtitles, state: StepState.FAILED }
					}
				}),
				AIRED
			)
		];
		expect(seasonStatus(statuses)).toMatchObject({
			stage: StatusStage.FAILED,
			watchable: 2,
			total: 3,
			label: '2/3 watchable'
		});
	});

	it('shows acquisition before processing when nothing failed', () => {
		const statuses = [
			episodeStatus(withSteps({ import: RUNNING }, { stage: Stage.IMPORTING }), AIRED),
			episodeStatus(
				available({
					steps: { ...available().steps, transcode: { ...stepsNotRun().transcode, ...RUNNING } }
				}),
				AIRED
			)
		];
		expect(seasonStatus(statuses).stage).toBe(StatusStage.IMPORTING);
	});

	it('leaves unwanted episodes out of the count and the state (HA12)', () => {
		const statuses = [
			episodeStatus(available(), AIRED),
			episodeStatus(pipelineRow({ stage: Stage.REQUESTED, wanted: false }), AIRED)
		];
		expect(seasonStatus(statuses)).toMatchObject({
			stage: StatusStage.AVAILABLE,
			label: '1/1 watchable'
		});
	});
});

describe('titleStatus', () => {
	it('gives a running download priority over a transcode, with speed and time left', () => {
		const rows = [
			available({
				episodeId: 'E1',
				steps: { ...available().steps, transcode: { ...stepsNotRun().transcode, ...RUNNING } }
			}),
			withSteps(
				{
					download: {
						state: StepState.RUNNING,
						percent: 64,
						speedBps: 13_002_342,
						secondsLeft: 360
					}
				},
				{ episodeId: 'E2', stage: Stage.DOWNLOADING }
			)
		];
		expect(titleStatus(rows)).toMatchObject({
			stage: StatusStage.DOWNLOADING,
			label: 'Downloading · 64%',
			percent: 64,
			detail: '12.4 MB/s · 6m left'
		});
	});

	it('names the transcode phase when nothing is acquired (HA05)', () => {
		const rows = [
			available({
				steps: {
					...available().steps,
					transcode: {
						...stepsNotRun().transcode,
						state: StepState.RUNNING,
						phase: 'UPLOADING',
						percent: 8
					}
				}
			})
		];
		expect(titleStatus(rows)).toMatchObject({
			stage: StatusStage.PROCESSING,
			label: 'Uploading · 8%',
			percent: 8
		});
	});

	it('shows available when nothing runs', () => {
		expect(titleStatus([available()])).toMatchObject({
			stage: StatusStage.AVAILABLE,
			label: 'Available'
		});
	});

	it('ignores an unwanted episode that waits while the wanted ones are available (HA12)', () => {
		const rows = [available(), pipelineRow({ stage: Stage.REQUESTED, wanted: false })];
		expect(titleStatus(rows).stage).toBe(StatusStage.AVAILABLE);
	});

	it('shows the least advanced stage of a title that has no file yet', () => {
		expect(titleStatus([pipelineRow({ stage: Stage.SEARCHING })])).toMatchObject({
			stage: StatusStage.SEARCHING,
			label: 'Searching'
		});
	});
});

describe('stepDetails', () => {
	it('lists the four steps in order with state, time, reason and agent', () => {
		const row = available({
			steps: {
				...available().steps,
				transcode: {
					...stepsNotRun().transcode,
					state: StepState.SKIPPED,
					at: '2026-10-11T11:53:00Z',
					reason: 'The file already uses AV1.',
					agentId: 'gpu-1'
				}
			}
		});
		const details = stepDetails(row);
		expect(details.map((detail) => detail.label)).toEqual([
			'Download',
			'Import',
			'Subtitles',
			'Transcode'
		]);
		expect(details[3]).toMatchObject({
			stateLabel: 'Skipped',
			at: '2026-10-11T11:53:00Z',
			reason: 'The file already uses AV1.',
			agentId: 'gpu-1'
		});
	});

	it('shows the release once when every step shares it', () => {
		const release = 'Slow.Horses.S04E02.2160p';
		const row = withSteps({ download: { release }, import: { release } });
		expect(sharedRelease(row)).toBe(release);
		expect(sharedRelease(withSteps({ download: { release }, import: { release: 'other' } }))).toBe(
			undefined
		);
	});
});
