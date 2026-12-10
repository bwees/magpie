import { RUN_GAP_MS } from './run-log';
import { describe, expect, it, vi } from 'vitest';
import type { LiveHandler, ResetListener } from '$lib/live/live-connection';
import type { LiveMessage } from '$lib/live/protocol';
import type { HistoryEntryResponse, PipelineRowResponse, TimelineEntryResponse } from '$lib/sdk';
import {
	LiveEventType,
	LoadStatus,
	PAGE_SIZE,
	Projection,
	type ActivitySource,
	type LiveEvents
} from './activity-source';
import { ActivityHistory, HistoryFilter } from './activity-history.svelte';
import { StatusStage } from '$lib/components/status';
import { Severity, Stage } from './pipeline';
import { StepState, stepsNotRun } from './steps';
import { TitlePipeline } from './title-pipeline.svelte';
import { COLLAPSED_ENTRIES, TitleTimeline } from './title-timeline.svelte';
import { JobState } from '$lib/transcode/gpu-jobs';

const TITLE = '01TITLE';
const OTHER_TITLE = '01OTHER';
const DOWNLOAD = '01DOWNLOAD';
const JOB = '01JOB';
const AT = '2026-10-11T12:00:00Z';
const HALF = 0.5;
const HALF_PERCENT = 50;

class FakeLive implements LiveEvents {
	readonly handlers = new Map<string, Set<LiveHandler>>();
	readonly resets = new Set<ResetListener>();

	on(type: string, handler: LiveHandler): () => void {
		const handlers = this.handlers.get(type) ?? new Set<LiveHandler>();
		handlers.add(handler);
		this.handlers.set(type, handlers);
		return () => handlers.delete(handler);
	}

	onReset(listener: ResetListener): () => void {
		this.resets.add(listener);
		return () => this.resets.delete(listener);
	}

	emit(type: string, data: unknown): void {
		const message: LiveMessage = { seq: 1, epoch: 'E', type, topic: '', data };
		this.handlers.get(type)?.forEach((handler) => handler(message));
	}
}

function row(overrides: Partial<PipelineRowResponse> = {}): PipelineRowResponse {
	return {
		titleId: TITLE,
		episodeId: null,
		season: 0,
		number: 0,
		downloadId: null,
		stage: Stage.REQUESTED,
		failed: false,
		detail: '',
		wanted: true,
		percent: null,
		requestId: null,
		steps: stepsNotRun(),
		updatedAt: AT,
		...overrides
	};
}

function entry(eventId: string): TimelineEntryResponse {
	return {
		eventId,
		at: AT,
		type: 'catalog.TitleAdded',
		severity: Severity.INFO,
		episodes: [],
		text: eventId,
		detail: '',
		milestone: true
	};
}

function source(overrides: Partial<ActivitySource> = {}): ActivitySource {
	return {
		pipeline: vi.fn(async () => []),
		timeline: vi.fn(async () => []),
		history: vi.fn(async () => []),
		...overrides
	};
}

const settle = () => new Promise((resolve) => setTimeout(resolve));

describe('TitlePipeline', () => {
	const AIRED = { released: true, monitored: true };

	it('gives each episode its status', async () => {
		const pipeline = vi.fn(async () => [
			row({ episodeId: 'E1', season: 1, number: 1, stage: Stage.AVAILABLE }),
			row({ episodeId: 'E2', season: 1, number: 2, stage: Stage.SEARCHING })
		]);
		const manager = new TitlePipeline(TITLE, source({ pipeline }));
		await manager.load();
		expect(manager.episodeStatus('E1', AIRED).stage).toBe(StatusStage.AVAILABLE);
		expect(manager.episodeStatus('E2', AIRED).label).toBe('Searching');
		expect(manager.episodeStatus('E3', AIRED).label).toBe('Missing');
		expect(manager.watchableCount).toBe(1);
	});

	it('refetches only for its own pipeline updates', async () => {
		const pipeline = vi.fn(async () => [row()]);
		const live = new FakeLive();
		const manager = new TitlePipeline(TITLE, source({ pipeline }));
		await manager.load();
		manager.connect(live);

		live.emit(LiveEventType.PROJECTION_UPDATED, {
			projection: Projection.PIPELINE,
			title: OTHER_TITLE
		});
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.TIMELINE, title: TITLE });
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.PIPELINE, title: TITLE });
		await settle();

		expect(pipeline).toHaveBeenCalledTimes(2);
		expect(manager.titleStatus.label).toBe('Waiting');
	});

	it('puts live download and transcode progress into the steps', async () => {
		const live = new FakeLive();
		const steps = stepsNotRun();
		steps.download = { ...steps.download, state: StepState.RUNNING };
		steps.transcode = { ...steps.transcode, state: StepState.RUNNING, jobId: JOB };
		const manager = new TitlePipeline(
			TITLE,
			source({
				pipeline: async () => [
					row({ episodeId: 'E1', stage: Stage.DOWNLOADING, downloadId: DOWNLOAD, steps })
				]
			})
		);
		await manager.load();
		manager.connect(live);

		live.emit(LiveEventType.DOWNLOAD_PROGRESSED, {
			download: DOWNLOAD,
			state: 'DOWNLOADING',
			progress: HALF,
			speedBps: 0,
			eta: 0
		});
		expect(manager.titleStatus).toMatchObject({ percent: HALF_PERCENT, detail: '0 B/s' });

		live.emit(LiveEventType.JOB_PROGRESSED, {
			job: JOB,
			stage: JobState.CHECKING,
			progress: HALF,
			eta: 0
		});
		expect(manager.row('E1')?.steps.transcode).toMatchObject({
			phase: JobState.CHECKING,
			percent: HALF_PERCENT
		});
	});

	it('shows the error when a reload fails, and keeps the rows when a refetch fails', async () => {
		const pipeline = vi.fn().mockResolvedValueOnce([row()]).mockRejectedValue(new Error('down'));
		const manager = new TitlePipeline(TITLE, source({ pipeline }));
		await manager.load();

		await manager.refresh();
		expect(manager.status).toBe(LoadStatus.READY);

		await manager.load();
		expect(manager.status).toBe(LoadStatus.ERROR);
	});

	it('shows an error until a retry succeeds', async () => {
		const pipeline = vi.fn().mockRejectedValueOnce(new Error('down')).mockResolvedValue([]);
		const manager = new TitlePipeline(TITLE, source({ pipeline }));

		await manager.load();
		expect(manager.status).toBe(LoadStatus.ERROR);

		await manager.retry();
		expect(manager.empty).toBe(true);
	});
});

describe('TitleTimeline', () => {
	it('adds new entries on top and keeps older pages', async () => {
		const firstPage = Array.from({ length: PAGE_SIZE }, (_, i) => entry(`e${PAGE_SIZE - i}`));
		const timeline = vi
			.fn()
			.mockResolvedValueOnce(firstPage)
			.mockResolvedValueOnce([entry('older')])
			.mockResolvedValueOnce([entry('newest'), ...firstPage.slice(0, -1)]);
		const live = new FakeLive();
		const manager = new TitleTimeline(TITLE, source({ timeline }));
		await manager.load();
		expect(manager.hasMore).toBe(true);

		await manager.loadMore();
		expect(manager.hasMore).toBe(false);
		manager.connect(live);
		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.TIMELINE, title: TITLE });
		await settle();

		expect(manager.entries[0].eventId).toBe('newest');
		expect(manager.entries.at(-1)?.eventId).toBe('older');
		expect(manager.entries).toHaveLength(PAGE_SIZE + 2);
	});

	it('groups steps into runs and shows milestones first, or every step on request', async () => {
		const step = (eventId: string, milestone: boolean, at: string) => ({
			...entry(eventId),
			at,
			milestone,
			type: milestone ? 'library.ItemAvailable' : 'acquisition.SearchStarted'
		});
		const manager = new TitleTimeline(
			TITLE,
			source({
				timeline: vi.fn(async () => [
					step('m2', true, '2026-10-11T12:00:00Z'),
					step('s1', false, '2026-10-11T11:59:00Z'),
					step('m1', true, '2026-10-09T12:00:00Z')
				])
			})
		);
		await manager.load();

		expect(manager.runs).toHaveLength(2);
		expect(manager.runs[0].entries.map((e) => e.eventId)).toEqual(['m2']);
		manager.showAllSteps(true);
		expect(manager.runs[0].entries.map((e) => e.eventId)).toEqual(['m2', 's1']);
		expect(manager.lines(manager.runs[0]).map((line) => line.milestone)).toEqual([true, false]);
	});

	it('shows the newest entries until expanded, then pages older ones', async () => {
		const apart = (i: number) => new Date(Date.parse(AT) - i * (RUN_GAP_MS + 1)).toISOString();
		const firstPage = Array.from({ length: PAGE_SIZE }, (_, i) => ({
			...entry(`e${i}`),
			at: apart(i)
		}));
		const manager = new TitleTimeline(TITLE, source({ timeline: vi.fn(async () => firstPage) }));
		await manager.load();

		expect(manager.shownRuns).toHaveLength(COLLAPSED_ENTRIES);
		expect(manager.canExpand).toBe(true);
		expect(manager.canLoadMore).toBe(false);

		manager.expand();

		expect(manager.shownRuns).toHaveLength(PAGE_SIZE);
		expect(manager.canExpand).toBe(false);
		expect(manager.canLoadMore).toBe(true);
	});
});

describe('ActivityHistory', () => {
	it('filters to warnings and errors', async () => {
		const history = vi.fn(async (): Promise<HistoryEntryResponse[]> => []);
		const manager = new ActivityHistory(source({ history }));

		await manager.setFilter(HistoryFilter.PROBLEMS);

		expect(history).toHaveBeenLastCalledWith(Severity.WARN, undefined);
		expect(manager.feed.empty).toBe(true);
	});
});
