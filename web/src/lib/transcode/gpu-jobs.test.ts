import { describe, expect, it, vi } from 'vitest';
import type { JobListResponse, JobProgressed, JobResponse } from '$lib/sdk';
import type { LiveHandler, ResetListener } from '$lib/live/live-connection';
import type { LiveMessage } from '$lib/live/protocol';
import { LoadStatus } from '$lib/load-status';
import { GpuJobsManager, type GpuJobsApi } from './gpu-jobs-manager.svelte';
import {
	JobEvent,
	JobState,
	QUEUED_PAGE_SIZE,
	detailLabel,
	isWaiting,
	jobName,
	kindLabel,
	stateLabel
} from './gpu-jobs';
import { SkipReason } from './transcode-settings';

const NANOS_PER_SECOND = 1e9;
const SERVER_ERROR = 500;

function job(id: string, change: Partial<JobResponse> = {}): JobResponse {
	return {
		id,
		kind: 'TRANSCODE',
		state: JobState.QUEUED,
		mediaFile: `file-${id}`,
		title: 't1',
		titleName: 'Dune',
		episodes: '',
		fileName: 'Dune (2021).mkv',
		origin: 'DOWNLOAD',
		targetCodec: 'HEVC_10',
		language: '',
		agent: null,
		agentName: '',
		attempt: 1,
		maxAttempts: 3,
		progress: 0,
		prefetched: false,
		error: '',
		queuedAt: '2026-10-12T00:00:00Z',
		notBefore: null,
		finishedAt: null,
		...change
	};
}

function list(jobs: JobResponse[], backlog = 0): JobListResponse {
	const counts: Record<string, number> = {};
	for (const j of jobs) counts[j.state] = (counts[j.state] ?? 0) + 1;
	return { jobs, counts, backlog, skipped: {}, total: jobs.length };
}

const isQueued = (j: JobResponse) => j.state === JobState.QUEUED;

/** The server lists the board without the queue, and gives the queue one page at a time. */
function fakeApi(jobs: JobResponse[], backlog = 0) {
	const queued = jobs.filter(isQueued);
	return {
		list: vi.fn(async () => ({
			...list(jobs, backlog),
			jobs: jobs.filter((j) => !isQueued(j)),
			total: jobs.length - queued.length
		})),
		queue: vi.fn(async (offset: number, limit: number) => ({
			...list(jobs, backlog),
			jobs: queued.slice(offset, offset + limit),
			total: queued.length
		})),
		cancel: vi.fn(async (id: string) => job(id, { state: JobState.CANCELLED })),
		retry: vi.fn(async (id: string) => job(id, { state: JobState.QUEUED })),
		dismiss: vi.fn(async () => undefined)
	} satisfies GpuJobsApi;
}

const notify = () => ({ success: vi.fn(), error: vi.fn() });

class FakeLive {
	handlers = new Map<string, LiveHandler>();
	reset: ResetListener | undefined;

	on(type: string, handler: LiveHandler) {
		this.handlers.set(type, handler);
		return () => this.handlers.delete(type);
	}

	onReset(listener: ResetListener) {
		this.reset = listener;
		return () => (this.reset = undefined);
	}

	emit(type: string, data: unknown = {}) {
		this.handlers.get(type)?.({ type, data } as LiveMessage);
	}
}

describe('GpuJobsManager', () => {
	it('counts skipped files and those waiting for a capable agent', async () => {
		const api = fakeApi([]);
		api.list.mockResolvedValueOnce({
			...list([]),
			skipped: { [SkipReason.NO_CAPABLE_AGENT]: 3, [SkipReason.LOW_BITRATE]: 2 }
		});
		const manager = new GpuJobsManager(api, notify());

		await manager.load();

		expect(manager.waitingForAgent).toBe(3);
		expect(manager.skippedCount).toBe(5);
		expect(manager.skipReasons).toEqual([SkipReason.LOW_BITRATE, SkipReason.NO_CAPABLE_AGENT]);
	});

	it('splits the list into running, queued and failed jobs', async () => {
		const manager = new GpuJobsManager(
			fakeApi(
				[
					job('a', { state: JobState.ENCODING }),
					job('b'),
					job('c', { state: JobState.FAILED }),
					job('d', { state: JobState.NOT_WORTH_IT })
				],
				1
			),
			notify()
		);
		await manager.load();
		expect(manager.status).toBe(LoadStatus.READY);
		expect(manager.running.map((j) => j.id)).toEqual(['a']);
		expect(manager.queued.map((j) => j.id)).toEqual(['b']);
		expect(manager.failed.map((j) => j.id)).toEqual(['c']);
		expect(manager.queuedCount).toBe(1);
		expect(manager.backlog).toBe(1);
	});

	it('dismisses a failed job from the list', async () => {
		const api = fakeApi([job('a', { state: JobState.FAILED })]);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();

		await manager.dismiss(manager.failed[0]);

		expect(api.dismiss).toHaveBeenCalledWith('a');
		expect(manager.failed).toEqual([]);
	});

	it('pages the queue on the server and reaches every queued job', async () => {
		const pages = 3;
		const lastPage = pages - 1;
		const queuedJobs = QUEUED_PAGE_SIZE * lastPage + 1;
		const queued = Array.from({ length: queuedJobs }, (_, i) => job(`q${i}`));
		const api = fakeApi(queued);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();

		expect(manager.queuedPages).toBe(pages);
		expect(manager.queuedOnPage).toHaveLength(QUEUED_PAGE_SIZE);
		for (let page = 0; page < pages; page++) await manager.nextQueuedPage();
		expect(manager.queuedPage).toBe(lastPage);
		expect(api.queue).toHaveBeenLastCalledWith(QUEUED_PAGE_SIZE * lastPage, QUEUED_PAGE_SIZE);
		expect(manager.queuedOnPage.map((j) => j.id)).toEqual([`q${queuedJobs - 1}`]);

		await manager.previousQueuedPage();
		expect(manager.queuedPage).toBe(lastPage - 1);
	});

	it('goes back a page when the last queue page empties', async () => {
		const queued = Array.from({ length: QUEUED_PAGE_SIZE + 1 }, (_, i) => job(`q${i}`));
		const api = fakeApi(queued);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();
		await manager.nextQueuedPage();

		api.queue.mockImplementation(async (offset: number, limit: number) => ({
			...list([]),
			jobs: queued.slice(0, QUEUED_PAGE_SIZE).slice(offset, offset + limit),
			total: QUEUED_PAGE_SIZE
		}));
		await manager.loadQueue();

		expect(manager.queuedPage).toBe(0);
		expect(manager.queuedOnPage).toHaveLength(QUEUED_PAGE_SIZE);
	});

	it('shows an error when the first load fails', async () => {
		const api = fakeApi([]);
		api.list.mockRejectedValueOnce(new Error(String(SERVER_ERROR)));
		const manager = new GpuJobsManager(api, notify());
		await manager.load();
		expect(manager.status).toBe(LoadStatus.ERROR);
		expect(manager.error).not.toBe('');
	});

	it('patches progress in place and reloads on lifecycle events', async () => {
		const api = fakeApi([job('a', { state: JobState.FETCHING, prefetched: true })]);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();
		const live = new FakeLive();
		const stop = manager.watch(live);

		const progressed: JobProgressed = {
			job: 'a',
			mediaFile: 'file-a',
			stage: JobState.ENCODING,
			progress: 0.4,
			speed: 2.5,
			eta: 90 * NANOS_PER_SECOND,
			prefetched: false
		};
		live.emit(JobEvent.PROGRESSED, progressed);
		expect(manager.jobs[0].state).toBe(JobState.ENCODING);
		expect(manager.jobs[0].progress).toBe(0.4);
		expect(manager.jobs[0].prefetched).toBe(false);
		expect(manager.details.get('a')).toEqual({ speed: 2.5, etaSeconds: 90 });
		expect(api.list).toHaveBeenCalledTimes(1);

		for (const event of [JobEvent.QUEUED, JobEvent.STARTED, JobEvent.FAILED, JobEvent.VERIFIED]) {
			live.emit(event);
		}
		live.reset?.();
		expect(api.list).toHaveBeenCalledTimes(6);
		stop();
		expect(live.handlers.size).toBe(0);
	});

	it('keeps a job running while the agent checks its output', async () => {
		const api = fakeApi([job('a', { state: JobState.ENCODING, progress: 1 })]);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();
		const live = new FakeLive();
		manager.watch(live);

		live.emit(JobEvent.PROGRESSED, {
			job: 'a',
			mediaFile: 'file-a',
			stage: JobState.CHECKING,
			progress: 0.25,
			speed: 12,
			eta: 300 * NANOS_PER_SECOND
		});

		expect(manager.running.map((j) => j.id)).toEqual(['a']);
		expect(stateLabel(manager.running[0])).toBe('Checking output');
		expect(manager.running[0].progress).toBe(0.25);
		expect(detailLabel(manager.running[0], manager.details.get('a'))).toBe(
			'12.0× realtime · 5m left'
		);
	});

	it('reloads when progress arrives for a job it does not list', async () => {
		const api = fakeApi([]);
		const manager = new GpuJobsManager(api, notify());
		await manager.load();
		const live = new FakeLive();
		manager.watch(live);
		live.emit(JobEvent.PROGRESSED, {
			job: 'unknown',
			stage: JobState.ENCODING,
			progress: 0,
			speed: 0,
			eta: 0
		});
		expect(api.list).toHaveBeenCalledTimes(2);
	});

	it('cancels and retries jobs', async () => {
		const api = fakeApi([
			job('a', { state: JobState.ENCODING }),
			job('b', { state: JobState.FAILED })
		]);
		const toasts = notify();
		const manager = new GpuJobsManager(api, toasts);
		await manager.load();

		await manager.cancel(manager.jobs[0]);
		expect(api.cancel).toHaveBeenCalledWith('a');
		expect(manager.jobs.map((j) => j.id)).toEqual(['b']);

		await manager.retry(manager.jobs[0]);
		expect(api.retry).toHaveBeenCalledWith('b');
		expect(manager.failed).toEqual([]);
		expect(api.queue).toHaveBeenCalledTimes(2);
		expect(toasts.success).toHaveBeenCalledTimes(2);
	});

	it('reports a failed action and frees the button', async () => {
		const api = fakeApi([job('a', { state: JobState.FAILED })]);
		api.retry.mockRejectedValueOnce(new Error('conflict'));
		const toasts = notify();
		const manager = new GpuJobsManager(api, toasts);
		await manager.load();

		await manager.retry(manager.jobs[0]);
		expect(toasts.error).toHaveBeenCalledOnce();
		expect(manager.busy.size).toBe(0);
	});
});

describe('gpu job labels', () => {
	it('names the kind with its target', () => {
		expect(kindLabel({ kind: 'TRANSCODE', targetCodec: 'HEVC_10', language: '' })).toBe(
			'Transcode · HEVC 10-bit'
		);
		expect(kindLabel({ kind: 'WHISPER', targetCodec: '', language: 'en' })).toBe(
			'Whisper · English'
		);
		expect(kindLabel({ kind: 'WHISPER', targetCodec: '', language: '' })).toBe('Whisper');
	});

	it('adds the episode to the title', () => {
		expect(jobName({ titleName: 'Show', episodes: 'S01E02', fileName: 'x.mkv' })).toBe(
			'Show S01E02'
		);
		expect(jobName({ titleName: '', episodes: '', fileName: 'x.mkv' })).toBe('x.mkv');
	});

	it('shows encode speed as realtime and transfers as bytes per second', () => {
		const encoding = { state: JobState.ENCODING, prefetched: false, progress: 0.5 };
		const uploading = { state: JobState.UPLOADING, prefetched: false, progress: 0.5 };
		expect(detailLabel(encoding, { speed: 2.5, etaSeconds: 90 })).toBe('2.5× realtime · 1m left');
		expect(detailLabel(uploading, { speed: 5 * 1024 ** 2, etaSeconds: 30 })).toBe(
			'5.0 MB/s · 30s left'
		);
		expect(detailLabel(encoding, undefined)).toBe('—');
	});

	it('shows a fetched prefetch as ready to encode and says why it waits', () => {
		const prefetched = { state: JobState.FETCHING, prefetched: true, progress: 1 };
		expect(stateLabel(prefetched)).toBe('Ready to encode');
		expect(detailLabel(prefetched, undefined)).toBe('Waits for a slot');
		expect(isWaiting(prefetched)).toBe(true);
		expect(stateLabel({ ...prefetched, progress: 0.5 })).toBe('Fetching source');
		expect(isWaiting({ ...prefetched, progress: 0.5 })).toBe(false);
	});

	it('says an offered job waits for its agent to accept', () => {
		const offered = { state: JobState.OFFERED, prefetched: false, progress: 0 };
		expect(stateLabel(offered)).toBe('Offered to an agent');
		expect(detailLabel(offered, undefined)).toBe('Waits for the agent to accept');
		expect(isWaiting(offered)).toBe(true);
	});
});
