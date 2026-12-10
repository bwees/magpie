import { describe, expect, it } from 'vitest';
import { Stage } from '$lib/activity/pipeline';
import { StepName, StepState, stepsNotRun } from '$lib/activity/steps';
import { StatusStage } from '$lib/components/status';
import { coverage, pipelineRow } from '$lib/testing/fixtures';
import { movieStatus, seriesStatus } from './library-status';

describe('movieStatus', () => {
	it.each([
		[Stage.REQUESTED, StatusStage.REQUESTED, 'Requested'],
		[Stage.SEARCHING, StatusStage.SEARCHING, 'Searching'],
		[Stage.IMPORTING, StatusStage.IMPORTING, 'Importing'],
		[Stage.AVAILABLE, StatusStage.AVAILABLE, 'Available']
	])('maps the %s stage', (stage, want, label) => {
		expect(movieStatus(pipelineRow({ stage }), true)).toEqual({ stage: want, label });
	});

	it('adds the percent to a download', () => {
		const steps = stepsNotRun();
		steps.download = { ...steps.download, state: StepState.RUNNING, percent: 42 };
		const row = pipelineRow({ stage: Stage.DOWNLOADING, steps });
		expect(movieStatus(row, false)).toEqual({
			stage: StatusStage.DOWNLOADING,
			label: 'Downloading 42%',
			percent: 42
		});
	});

	it('adds the reason to a failure', () => {
		const row = pipelineRow({
			stage: Stage.SEARCHING,
			failed: true,
			detail: 'No release met the profile'
		});
		expect(movieStatus(row, false)).toEqual({
			stage: StatusStage.FAILED,
			label: 'Failed: No release met the profile'
		});
	});

	it('shows processing while a transcode runs on an available movie', () => {
		const steps = stepsNotRun();
		steps[StepName.TRANSCODE].state = StepState.RUNNING;
		const row = pipelineRow({ stage: Stage.AVAILABLE, steps });
		expect(movieStatus(row, true).stage).toBe(StatusStage.PROCESSING);
	});

	it('says Missing with no stage and no file, and Available with a file', () => {
		expect(movieStatus(undefined, false)).toEqual({ stage: StatusStage.MISSING, label: 'Missing' });
		expect(movieStatus(undefined, true)).toEqual({
			stage: StatusStage.AVAILABLE,
			label: 'Available'
		});
	});
});

describe('seriesStatus', () => {
	it('says Complete when every wanted episode has a file', () => {
		expect(seriesStatus(coverage({ episodesWanted: 3, episodesWithFile: 3 }))).toEqual({
			stage: StatusStage.AVAILABLE,
			label: 'Complete'
		});
	});

	it('names the missing episodes', () => {
		expect(seriesStatus(coverage({ episodesWanted: 13, episodesWithFile: 10 }))).toEqual({
			stage: StatusStage.INCOMPLETE,
			label: '3 episodes missing'
		});
		expect(seriesStatus(coverage({ episodesWanted: 2, episodesWithFile: 1 }))?.label).toBe(
			'1 episode missing'
		);
	});

	it('shows nothing until coverage arrives', () => {
		expect(seriesStatus(undefined)).toBeUndefined();
	});
});
