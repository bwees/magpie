import { describe, expect, it } from 'vitest';
import type { JobResponse } from '$lib/sdk';
import { StatusTone } from '$lib/components/status';
import { DownloadState } from '$lib/downloads/downloads';
import { download, pipelineRow } from '$lib/testing/fixtures';
import { JobState } from '$lib/transcode/gpu-jobs';
import { Stage } from './pipeline';
import { workList } from './work-list';

const job = (change: Partial<JobResponse>) =>
	({
		id: 'j1',
		kind: 'TRANSCODE',
		title: 'S1',
		titleName: 'Severance',
		episodes: 'S01E01',
		agentName: 'gpu-box',
		state: JobState.ENCODING,
		progress: 0.419,
		prefetched: false,
		...change
	}) as JobResponse;

const episode = (number: number, stage: Stage, failed = false) =>
	pipelineRow({ titleId: 'S1', episodeId: `E${number}`, season: 2, number, stage, failed });

describe('workList', () => {
	it('puts all the work of a title together, with what downloads first', () => {
		const [series, movie] = workList({
			downloads: [
				download('d1', { title: 'S1', episodes: ['E1', 'E2'], progress: 0.5, speedBps: 2048 }),
				download('d2', { title: 'M1', state: DownloadState.STALLED, progress: 0 })
			],
			jobs: [job({})],
			jobDetail: () => undefined,
			rows: [1, 2].map((number) => episode(number, Stage.DOWNLOADING))
		});

		expect(series.lines).toMatchObject([
			{ scope: 'S02E01–E02', step: 'Downloading', tone: StatusTone.ACQUIRING, percent: 50 },
			{ scope: 'S01E01', step: 'Encoding', tone: StatusTone.PROCESSING, percent: 41 }
		]);
		expect(movie.lines).toMatchObject([{ step: 'Stalled', tone: StatusTone.WAITING, detail: '' }]);
	});

	it('shows searches and imports from the pipeline, but not what failed', () => {
		const work = workList({
			downloads: [],
			jobs: [],
			jobDetail: () => undefined,
			rows: [
				episode(1, Stage.IMPORTING),
				episode(2, Stage.IMPORTING),
				episode(3, Stage.IMPORTING, true),
				episode(4, Stage.AVAILABLE)
			]
		});

		expect(work.flatMap((title) => title.lines)).toMatchObject([
			{ scope: 'S02E01–E02', step: 'Importing' }
		]);
	});

	it('gives no percent to a job that waits for a slot', () => {
		const [{ lines }] = workList({
			downloads: [],
			jobs: [job({ state: JobState.FETCHING, prefetched: true, progress: 1 })],
			jobDetail: () => undefined,
			rows: []
		});

		expect(lines[0]).toMatchObject({ percent: undefined, detail: 'Waits for a slot' });
	});
});
