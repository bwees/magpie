import { describe, expect, it } from 'vitest';
import { Stage } from '$lib/activity/pipeline';
import { StepName, StepState, stepsNotRun } from '$lib/activity/steps';
import { StatusStage } from '$lib/components/status';
import type { PipelineRowResponse, PipelineStepResponse } from '$lib/sdk';
import { pipelineRow } from '$lib/testing/fixtures';
import {
	episodeStatus,
	seasonStatus,
	stepDetails,
	stepsExplain,
	titleStatus,
	type EpisodeFacts
} from './title-status';

const AIRED: EpisodeFacts = { released: true, monitored: true };

type StepOverrides = Partial<Record<StepName, Partial<PipelineStepResponse>>>;

function withSteps(
	steps: StepOverrides,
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
const FAILED = { state: StepState.FAILED };
const UNWANTED = pipelineRow({ stage: Stage.REQUESTED, wanted: false });
const available = (steps: StepOverrides = {}, overrides: Partial<PipelineRowResponse> = {}) =>
	withSteps(
		{ download: DONE, import: DONE, subtitles: DONE, transcode: DONE, ...steps },
		{ stage: Stage.AVAILABLE, ...overrides }
	);

describe('episodeStatus', () => {
	it.each([
		['a finished episode', available(), StatusStage.AVAILABLE, 'Available', true],
		[
			'a download with its percent',
			withSteps({ download: { ...RUNNING, percent: 42 } }, { stage: Stage.DOWNLOADING }),
			StatusStage.DOWNLOADING,
			'Downloading 42%',
			false
		],
		[
			'an import',
			withSteps({ download: DONE, import: RUNNING }, { stage: Stage.IMPORTING }),
			StatusStage.IMPORTING,
			'Importing',
			false
		],
		[
			'a running transcode on a watchable episode with the named phase',
			available({ transcode: { ...RUNNING, phase: 'ENCODING', percent: 41 } }),
			StatusStage.PROCESSING,
			'Encoding 41%',
			true
		],
		[
			'a failed subtitle step on an available episode (LB08)',
			available({ subtitles: FAILED }),
			StatusStage.FAILED,
			'Subtitles failed',
			true
		],
		[
			'a failed transcode on an available episode (LB08)',
			available({ transcode: FAILED }),
			StatusStage.FAILED,
			'Transcode failed',
			true
		],
		[
			'a failed search from the row when no step failed',
			pipelineRow({ stage: Stage.SEARCHING, failed: true, detail: 'No release met the profile' }),
			StatusStage.SEARCHING,
			'No release met the profile',
			false
		],
		[
			'queued work after the import as waiting',
			available({ transcode: { state: StepState.QUEUED } }),
			StatusStage.MISSING,
			'Waiting for transcode',
			true
		]
	])('shows %s', (_, row, stage, label, watchable) => {
		expect(episodeStatus(row, AIRED)).toMatchObject({ stage, label, watchable });
	});

	it('names episodes with no row by why they have none', () => {
		expect(episodeStatus(undefined, AIRED).label).toBe('Missing');
		expect(episodeStatus(undefined, { released: false, monitored: true }).label).toBe('Not aired');
		expect(episodeStatus(undefined, { released: true, monitored: false }).label).toBe(
			'Not monitored'
		);
	});

	it('takes the wanted flag from the server row (HA12)', () => {
		expect(episodeStatus(UNWANTED, AIRED)).toMatchObject({ wanted: false, label: 'Not monitored' });
	});
});

describe('seasonStatus', () => {
	const statuses = (rows: PipelineRowResponse[]) => rows.map((row) => episodeStatus(row, AIRED));

	it('counts watchable episodes and gives a failure priority', () => {
		const rows = [
			available(),
			withSteps({ download: RUNNING }, { stage: Stage.DOWNLOADING }),
			available({ subtitles: FAILED })
		];
		expect(seasonStatus(statuses(rows))).toMatchObject({
			stage: StatusStage.FAILED,
			watchable: 2,
			total: 3,
			label: '2/3 watchable'
		});
	});

	it('shows acquisition before processing when nothing failed', () => {
		const rows = [
			withSteps({ import: RUNNING }, { stage: Stage.IMPORTING }),
			available({ transcode: RUNNING })
		];
		expect(seasonStatus(statuses(rows)).stage).toBe(StatusStage.IMPORTING);
	});

	it('leaves unwanted episodes out of the count and the state (HA12)', () => {
		expect(seasonStatus(statuses([available(), UNWANTED]))).toMatchObject({
			stage: StatusStage.AVAILABLE,
			label: '1/1 watchable'
		});
	});
});

describe('titleStatus', () => {
	it('gives a running download priority over a transcode, with speed and time left', () => {
		const rows = [
			available({ transcode: RUNNING }, { episodeId: 'E1' }),
			withSteps(
				{ download: { ...RUNNING, percent: 64, speedBps: 13_002_342, secondsLeft: 360 } },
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
		const rows = [available({ transcode: { ...RUNNING, phase: 'UPLOADING', percent: 8 } })];
		expect(titleStatus(rows)).toMatchObject({
			stage: StatusStage.PROCESSING,
			label: 'Uploading · 8%',
			percent: 8
		});
	});

	it('shows available and ignores an unwanted episode that waits (HA12)', () => {
		expect(titleStatus([available(), UNWANTED])).toMatchObject({
			stage: StatusStage.AVAILABLE,
			label: 'Available'
		});
	});

	it('shows the least advanced stage of a title that has no file yet', () => {
		expect(titleStatus([pipelineRow({ stage: Stage.SEARCHING })])).toMatchObject({
			stage: StatusStage.SEARCHING,
			label: 'Searching'
		});
	});
});

describe('stepDetails', () => {
	it('lists the four steps in order with their state, time and note', () => {
		const at = '2026-10-11T11:53:00Z';
		const details = stepDetails(
			available({
				subtitles: { ...FAILED, reason: 'No subtitle met the score limit.' },
				transcode: { state: StepState.SKIPPED, at, reason: 'The file already uses AV1.' }
			})
		);
		expect(details.map(({ label, stateLabel, note }) => [label, stateLabel, note])).toEqual([
			['Download', 'Done', ''],
			['Import', 'Done', ''],
			['Subtitles', 'Failed', 'No subtitle met the score limit.'],
			['Transcode', 'Skipped', 'Skipped. The file already uses AV1.']
		]);
		expect(details[3].at).toBe(at);
	});

	it('shows a running download as acquisition and a running transcode as processing', () => {
		const details = stepDetails(withSteps({ download: RUNNING, transcode: RUNNING }));
		expect(details[0].stage).toBe(StatusStage.DOWNLOADING);
		expect(details[3].stage).toBe(StatusStage.PROCESSING);
	});
});

describe('stepsExplain', () => {
	it.each([
		['no step ran', withSteps({}), false],
		['a step failed', withSteps({ download: FAILED }, { failed: true }), true],
		['the row failed outside its steps', withSteps({ download: DONE }, { failed: true }), false]
	])('%s', (_, row, explained) => {
		expect(stepsExplain(row)).toBe(explained);
	});
});
