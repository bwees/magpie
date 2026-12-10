import { describe, expect, it, vi } from 'vitest';
import type { AttentionItemResponse, PipelineRowResponse } from '$lib/sdk';
import { LiveEventType, Projection } from '$lib/activity/activity-source';
import { AttentionKind, AttentionTier } from '$lib/activity/attention';
import { AttentionList } from '$lib/activity/attention-list.svelte';
import type { ActivityFeeds } from '$lib/activity/feeds';
import { LivePipeline } from '$lib/activity/live-pipeline.svelte';
import { Stage } from '$lib/activity/pipeline';
import { StatusTone } from '$lib/components/status';
import { StepState, stepsNotRun } from '$lib/activity/steps';
import { JobState } from '$lib/transcode/gpu-jobs';
import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
import { LoadStatus } from '$lib/load-status';
import { coalesce } from '$lib/live/coalesce';
import { FakeLive, settle } from '$lib/live/fake-live';
import type { RequestsApi } from '$lib/requests/requests-api';
import { RequestEvent, RequestStatus } from '$lib/requests/requests';
import { attentionItem, media, pipelineRow, request, title } from '$lib/testing/fixtures';
import { MyRequests } from './my-requests.svelte';
import { RecentlyActive } from './recently-active.svelte';
import { Trending } from './trending.svelte';

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const HALF = 0.5;
const HALF_PERCENT = 50;
const ME = 'U1';

function feeds(overrides: Partial<ActivityFeeds> = {}): ActivityFeeds {
	return {
		attention: vi.fn(async () => []),
		active: vi.fn(async () => []),
		recent: vi.fn(async () => []),
		stages: vi.fn(async () => []),
		requestStages: vi.fn(async () => []),
		...overrides
	};
}

function deferred<T>() {
	let resolve!: (value: T) => void;
	let reject!: (error: unknown) => void;
	const promise = new Promise<T>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

describe('coalesce', () => {
	it('runs once more after a burst instead of once per call', async () => {
		const gate = deferred<void>();
		const run = vi.fn(() => gate.promise);
		const refetch = coalesce(run);
		const first = refetch();
		void refetch();
		void refetch();
		gate.resolve();
		await first;
		await settle();
		expect(run).toHaveBeenCalledTimes(2);
	});
});

describe('Needs you', () => {
	it('shows a skeleton, then the items, and the empty state when nothing is open', async () => {
		const gate = deferred<AttentionItemResponse[]>();
		const list = new AttentionList(feeds({ attention: () => gate.promise }));
		const loading = list.load();
		expect(list.block.status).toBe(LoadStatus.LOADING);
		gate.resolve([]);
		await loading;
		expect(list.block.empty).toBe(true);
	});

	it('shows an inline error with Retry and keeps the shown items when a refetch fails', async () => {
		const attention = vi.fn<ActivityFeeds['attention']>().mockRejectedValueOnce(new Error('down'));
		const list = new AttentionList(feeds({ attention }));
		await list.load();
		expect(list.block.status).toBe(LoadStatus.ERROR);

		attention.mockResolvedValueOnce([attentionItem()]);
		await list.block.load();
		expect(list.count).toBe(1);

		attention.mockRejectedValueOnce(new Error('down'));
		await list.block.refresh();
		expect(list.block.status).toBe(LoadStatus.READY);
		expect(list.count).toBe(1);
	});

	it('refetches when an attention item opens or clears', async () => {
		const attention = vi.fn<ActivityFeeds['attention']>().mockResolvedValue([]);
		const list = new AttentionList(feeds({ attention }));
		const live = new FakeLive();
		await list.load();
		const stop = list.watch(live);

		attention.mockResolvedValue([attentionItem()]);
		live.emit(LiveEventType.ATTENTION_CHANGED, { item: 'A1', open: true, count: 1 });
		await settle();
		expect(list.count).toBe(1);
		stop();
		expect(live.listeners).toBe(0);
	});

	it('counts only the problems that need the user, not requests or Watching items', async () => {
		const list = new AttentionList(
			feeds({
				attention: async () => [
					attentionItem(),
					attentionItem({ id: 'A2', kind: AttentionKind.REQUEST_PENDING }),
					attentionItem({ id: 'A3', tier: AttentionTier.WATCHING })
				]
			})
		);
		await list.load();
		expect(list.count).toBe(1);
	});
});

describe('Live now', () => {
	const SPEED_BPS = 18.2 * 1024 ** 2;
	const SECONDS_LEFT = 240;
	const PACK_EPISODES = 8;

	function downloadingRow(overrides: Partial<PipelineRowResponse> = {}): PipelineRowResponse {
		const steps = stepsNotRun();
		steps.download = { ...steps.download, state: StepState.RUNNING, phase: 'DOWNLOADING' };
		return pipelineRow({ stage: Stage.DOWNLOADING, downloadId: 'D1', steps, ...overrides });
	}

	function transcodingRow(): PipelineRowResponse {
		const steps = stepsNotRun();
		steps.transcode = {
			...steps.transcode,
			state: StepState.RUNNING,
			jobId: 'J1',
			phase: JobState.ENCODING
		};
		return pipelineRow({ titleId: 'T2', stage: Stage.AVAILABLE, steps });
	}

	const searching = pipelineRow({
		titleId: 'T3',
		stage: Stage.SEARCHING,
		detail: '7 of 9 trackers answered'
	});

	async function livePipeline(rows: PipelineRowResponse[]) {
		const pipeline = new LivePipeline(feeds({ active: vi.fn(async () => rows) }));
		const live = new FakeLive();
		await pipeline.load();
		pipeline.watch(live);
		return { pipeline, live };
	}

	it('shows one row per title with its active count, and counts searches (HA03)', async () => {
		const pack = Array.from({ length: PACK_EPISODES }, (_, i) =>
			downloadingRow({ episodeId: `E${i + 1}`, season: 1, number: i + 1 })
		);
		const { pipeline } = await livePipeline([...pack, searching]);

		expect(pipeline.titles.map((title) => [title.titleId, title.active])).toEqual([
			['T1', PACK_EPISODES],
			['T3', 1]
		]);
		expect(pipeline.count).toBe(2);
		const search = pipeline.titles[1];
		expect(search.step).toBe('Searching');
		expect(search.detail).toBe('7 of 9 trackers answered');
		expect(search.running).toBe(false);
	});

	it('shows the download speed and time left from progress events, without a refetch', async () => {
		const active = vi.fn(async () => [downloadingRow()]);
		const pipeline = new LivePipeline(feeds({ active }));
		const live = new FakeLive();
		await pipeline.load();
		pipeline.watch(live);

		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, {
			download: 'D1',
			state: 'DOWNLOADING',
			progress: HALF,
			speedBps: SPEED_BPS,
			eta: SECONDS_LEFT * 1e9
		});

		const [title] = pipeline.titles;
		expect(title.step).toBe('Downloading');
		expect(title.percent).toBe(HALF_PERCENT);
		expect(title.detail).toBe('18.2 MB/s · 4m left');
		expect(active).toHaveBeenCalledTimes(1);
	});

	it('names the transcode phase, so a new phase does not read as the old one (HA05)', async () => {
		const { pipeline, live } = await livePipeline([transcodingRow()]);

		live.emit(LiveEventType.JOB_PROGRESSED, { job: 'J1', stage: JobState.ENCODING, progress: 1 });
		live.emit(LiveEventType.JOB_PROGRESSED, {
			job: 'J1',
			stage: JobState.CHECKING,
			progress: HALF
		});

		const [title] = pipeline.titles;
		expect(title.step).toBe('Checking output');
		expect(title.percent).toBe(HALF_PERCENT);
	});

	it('keeps the last values and marks them paused while offline (HA07)', async () => {
		let online = true;
		const { pipeline, live } = await livePipeline([downloadingRow()]);
		const stop = pipeline.followConnection(() => online);
		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, {
			download: 'D1',
			state: 'DOWNLOADING',
			progress: HALF,
			speedBps: SPEED_BPS,
			eta: 0
		});

		online = false;
		pipeline.store.sample();

		expect(pipeline.titles[0].stale).toBe(true);
		expect(pipeline.titles[0].percent).toBe(HALF_PERCENT);
		expect(pipeline.store.samples.at(-1)?.downBps).toBeNull();
		stop();
	});

	it('has no percent before the first sample, so the bar shows unknown progress (HV-07)', async () => {
		const { pipeline } = await livePipeline([downloadingRow()]);

		expect(pipeline.titles[0].running).toBe(true);
		expect(pipeline.titles[0].percent).toBeNull();
	});

	it('refetches when the pipeline projection changes, and shows the empty state', async () => {
		const active = vi
			.fn<() => Promise<PipelineRowResponse[]>>()
			.mockResolvedValue([downloadingRow()]);
		const pipeline = new LivePipeline(feeds({ active }));
		const live = new FakeLive();
		await pipeline.load();
		pipeline.watch(live);

		active.mockResolvedValue([]);
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.TIMELINE, title: 'T1' });
		await settle();
		expect(active).toHaveBeenCalledTimes(1);
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.PIPELINE, title: 'T1' });
		await settle();
		expect(pipeline.block.empty).toBe(true);
	});
});

describe('Recently active', () => {
	it('loads the recent rows with their titles', async () => {
		const byId = vi.fn(async (ids: string[]) => ids.map((id) => title({ id })));
		const recent = new RecentlyActive(
			new TitleDirectory(byId),
			feeds({
				recent: async () => [pipelineRow({ titleId: 'T1' }), pipelineRow({ titleId: 'T2' })]
			})
		);
		await recent.load();
		expect(recent.rows).toHaveLength(2);
		expect(recent.directory.get('T2')?.id).toBe('T2');
		expect(byId).toHaveBeenCalledWith(['T1', 'T2']);
	});

	it('shows an inline error on failure and recovers on Retry', async () => {
		const recentFeed = vi.fn<ActivityFeeds['recent']>().mockRejectedValueOnce(new Error('down'));
		const recent = new RecentlyActive(
			new TitleDirectory(async () => []),
			feeds({ recent: recentFeed })
		);
		await recent.load();
		expect(recent.block.status).toBe(LoadStatus.ERROR);
		recentFeed.mockResolvedValueOnce([]);
		await recent.block.load();
		expect(recent.block.empty).toBe(true);
	});
});

describe('Requester home', () => {
	function requestsApi(items = [request()]): RequestsApi {
		return {
			list: vi.fn(async () => ({ items, counts: [], total: items.length })),
			create: vi.fn(),
			approve: vi.fn(),
			decline: vi.fn(),
			retry: vi.fn(),
			cancel: vi.fn(),
			defaultProfile: vi.fn(),
			media: vi.fn(async () => media({ name: 'Dune' }))
		};
	}

	it('lists only the viewer’s requests, with the stage while they are on their way', async () => {
		const mine = request({ id: 'R1', status: RequestStatus.PROCESSING, titleId: 'T1' });
		const pending = request({ id: 'R2', status: RequestStatus.PENDING });
		const theirs = request({ id: 'R3', requester: { id: 'U2', displayName: 'Bo' } });
		const home = new MyRequests(
			ME,
			requestsApi([mine, pending, theirs]),
			feeds({
				requestStages: async () => [
					pipelineRow({ requestId: 'R1', stage: Stage.DOWNLOADING, detail: 'Upgrade' })
				]
			})
		);
		await home.load();
		expect(home.items.map((r) => r.id)).toEqual(['R1', 'R2']);
		expect(home.badge(mine)).toEqual({ label: 'Downloading', failed: false, detail: 'Upgrade' });
		expect(home.badge(pending).label).toBe('Pending');
		expect(home.nameOf(mine)).toBe('Dune');
	});

	it('takes the stage from the requested seasons, not from the whole title (HA02)', async () => {
		const seasonTwo = request({
			id: 'R1',
			status: RequestStatus.PROCESSING,
			titleId: 'T1',
			kind: 'SERIES',
			scope: 'SEASONS',
			seasons: [2]
		});
		const titleStage = vi.fn(async () => [pipelineRow({ stage: Stage.REQUESTED })]);
		const requestStages = vi.fn(async () => [
			pipelineRow({ requestId: 'R1', season: 2, stage: Stage.DOWNLOADING })
		]);
		const home = new MyRequests(
			ME,
			requestsApi([seasonTwo]),
			feeds({ stages: titleStage, requestStages })
		);

		await home.load();

		expect(requestStages).toHaveBeenCalledWith(['R1']);
		expect(titleStage).not.toHaveBeenCalled();
		expect(home.badge(seasonTwo).label).toBe('Downloading');
		expect(home.tone(seasonTwo)).toBe(StatusTone.ACQUIRING);
	});

	it('shows why a request was declined or failed (HA13)', async () => {
		const declined = request({
			id: 'R1',
			status: RequestStatus.DECLINED,
			declineReason: 'Already on the shelf'
		});
		const failed = request({
			id: 'R2',
			status: RequestStatus.FAILED,
			failureReason: 'TMDB has no such title'
		});
		const home = new MyRequests(ME, requestsApi([declined, failed]), feeds());
		await home.load();

		expect(home.badge(declined)).toEqual({
			label: 'Declined',
			failed: true,
			detail: 'Already on the shelf'
		});
		expect(home.badge(failed).detail).toBe('TMDB has no such title');
		expect(home.tone(declined)).toBe(StatusTone.INFO);
		expect(home.tone(failed)).toBe(StatusTone.ACTION);
	});

	it('shows the three newest requests on Home', async () => {
		const ids = ['R1', 'R2', 'R3', 'R4'];
		const home = new MyRequests(ME, requestsApi(ids.map((id) => request({ id }))), feeds());
		await home.load();

		expect(home.recent.map((r) => r.id)).toEqual(['R1', 'R2', 'R3']);
	});

	it('refetches a stage on a pipeline update and the list on request events', async () => {
		const mine = request({ status: RequestStatus.APPROVED, titleId: 'T1' });
		const api = requestsApi([mine]);
		const stages = vi
			.fn<ActivityFeeds['requestStages']>()
			.mockResolvedValue([pipelineRow({ requestId: 'R1', stage: Stage.SEARCHING })]);
		const home = new MyRequests(ME, api, feeds({ requestStages: stages }));
		const live = new FakeLive();
		await home.load();
		home.watch(live);

		stages.mockResolvedValue([pipelineRow({ requestId: 'R1', stage: Stage.IMPORTING })]);
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.PIPELINE, title: 'T1' });
		await settle();
		expect(home.badge(mine).label).toBe('Importing');

		live.emit(RequestEvent.APPROVED, { request: 'R1' });
		await settle();
		expect(api.list).toHaveBeenCalledTimes(2);
	});

	it('shows the error state when the requests can’t load', async () => {
		const api = requestsApi();
		api.list = vi.fn(async () => Promise.reject(new Error('down')));
		const home = new MyRequests(ME, api, feeds());
		await home.load();
		expect(home.block.status).toBe(LoadStatus.ERROR);
	});

	it('shows the trending row, or its error with Retry', async () => {
		const source = vi
			.fn()
			.mockRejectedValueOnce(new Error('down'))
			.mockResolvedValueOnce([media()]);
		const trending = new Trending(source);
		await trending.load();
		expect(trending.block.status).toBe(LoadStatus.ERROR);
		await trending.load();
		expect(trending.items).toHaveLength(1);
	});
});
