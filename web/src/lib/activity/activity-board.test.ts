import { describe, expect, it, vi } from 'vitest';
import type {
	AgentResponse,
	DownloadResponse,
	ImportResponse,
	JobListResponse,
	JobResponse
} from '$lib/sdk';
import { BlocklistManager } from '$lib/downloads/blocklist-manager.svelte';
import { DownloadsManager } from '$lib/downloads/downloads-manager.svelte';
import { DownloadState } from '$lib/downloads/downloads';
import { ImportStatus, MediaKind } from '$lib/library/library';
import { download } from '$lib/testing/fixtures';
import { ImportsManager } from '$lib/library/imports-manager.svelte';
import { AgentsManager } from '$lib/transcode/agents-manager.svelte';
import { GpuJobsManager } from '$lib/transcode/gpu-jobs-manager.svelte';
import { JobState } from '$lib/transcode/gpu-jobs';
import { ActivityHistory } from './activity-history.svelte';
import type { ActivitySource, LiveEvents } from './activity-source';
import { ActivityBoard, ActivitySheet, type BoardParts } from './activity-board.svelte';

const AGENT = 'agent-1';
const OTHER_AGENT = 'agent-2';

const quietLive = (): LiveEvents => ({ on: () => () => {}, onReset: () => () => {} });

const notifier = () => ({ success: vi.fn(), error: vi.fn() });

function importRow(download: string, status: ImportStatus): ImportResponse {
	return {
		download,
		status,
		attempts: 1,
		episodes: [],
		files: [],
		kind: MediaKind.MOVIE,
		reason: 'Two files match',
		releaseName: `Release-${download}`,
		title: 't1',
		titleName: 'Dune',
		updatedAt: '2026-10-11T12:00:00Z'
	};
}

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

/** An agent whose GPUs allow these slots. usableSlots is what the server counts on the healthy GPUs. */
function agent(slots: number[], usableSlots = 0): AgentResponse {
	return {
		id: AGENT,
		hostname: 'gpu-box',
		version: '1',
		ffmpegVersion: '7',
		mode: 'DOWNLOAD_FIRST',
		slotsOverride: null,
		online: true,
		draining: false,
		lastSeenAt: '',
		scratchFreeBytes: 0,
		throughputBps: 0,
		lifetimeSavedBytes: 0,
		usableSlots,
		devices: slots.map((count, i) => ({
			id: `cuda:${i}`,
			name: 'RTX 3090',
			vendor: 'NVIDIA',
			driver: '560',
			healthy: true,
			maxSessions: 0,
			slots: count,
			capabilities: []
		}))
	};
}

function parts(
	imports: ImportResponse[] = [],
	jobs: JobListResponse = { jobs: [], counts: {}, backlog: 0, skipped: {}, total: 0 }
) {
	const source: ActivitySource = {
		pipeline: vi.fn(async () => []),
		timeline: vi.fn(async () => []),
		history: vi.fn(async () => [])
	};
	const api = {
		downloads: { list: vi.fn(async (): Promise<DownloadResponse[]> => []), remove: vi.fn() },
		imports: { list: vi.fn(async () => imports), retry: vi.fn(), remove: vi.fn(), map: vi.fn() },
		jobs: {
			list: vi.fn(async () => jobs),
			queue: vi.fn(async () => ({ ...jobs, jobs: [], total: 0 })),
			cancel: vi.fn(),
			retry: vi.fn(),
			dismiss: vi.fn()
		},
		agents: {
			list: vi.fn(async (): Promise<AgentResponse[]> => []),
			update: vi.fn(),
			retest: vi.fn()
		},
		blocklist: { list: vi.fn(async () => []), remove: vi.fn() },
		source
	};
	const board: BoardParts = {
		downloads: new DownloadsManager(api.downloads, notifier()),
		imports: new ImportsManager(api.imports, notifier()),
		jobs: new GpuJobsManager(api.jobs, notifier()),
		agents: new AgentsManager(api.agents, notifier()),
		blocklist: new BlocklistManager(api.blocklist, notifier()),
		history: new ActivityHistory(source)
	};
	return { api, board };
}

describe('ActivityBoard', () => {
	it('loads only downloads for a file manager', async () => {
		const { api, board } = parts();
		const stop = new ActivityBoard(false, board).start(quietLive());
		await vi.waitFor(() => expect(api.downloads.list).toHaveBeenCalled());
		stop();

		expect(api.imports.list).not.toHaveBeenCalled();
		expect(api.jobs.list).not.toHaveBeenCalled();
		expect(api.agents.list).not.toHaveBeenCalled();
		expect(api.blocklist.list).not.toHaveBeenCalled();
		expect(api.source.history).not.toHaveBeenCalled();
	});

	it('loads every panel for an admin', async () => {
		const { api, board } = parts();
		const stop = new ActivityBoard(true, board).start(quietLive());
		await vi.waitFor(() => expect(api.source.history).toHaveBeenCalled());
		stop();

		expect(api.imports.list).toHaveBeenCalled();
		expect(api.jobs.list).toHaveBeenCalled();
		expect(api.agents.list).toHaveBeenCalled();
		expect(api.blocklist.list).toHaveBeenCalled();
	});

	it('opens the mapping and the Remove & blocklist confirm for a stopped import by its download', async () => {
		const stopped = importRow('d1', ImportStatus.MANUAL);
		const { board } = parts([stopped]);
		const activity = new ActivityBoard(true, board);
		await board.imports.load();

		activity.importActions.mapFiles('d1');
		activity.importActions.removeAndBlocklist('d1');
		activity.importActions.mapFiles('unknown');

		expect(board.imports.mapping).toEqual(stopped);
		expect(board.imports.confirmingRemove).toEqual(stopped);
	});

	it('counts an agent’s busy slots the way the scheduler does', async () => {
		const { board } = parts([], {
			jobs: [
				job('j1', { state: JobState.ENCODING, agent: AGENT }),
				job('j2', { state: JobState.QUEUED, agent: AGENT }),
				job('j3', { state: JobState.ENCODING, agent: OTHER_AGENT }),
				job('j4', { state: JobState.FETCHING, agent: AGENT, prefetched: true }),
				job('j5', { state: JobState.VERIFYING, agent: AGENT })
			],
			counts: {},
			backlog: 0,
			skipped: {},
			total: 0
		});
		const activity = new ActivityBoard(true, board);
		await board.jobs.load();
		const unhealthyGpuSlots = 2;
		const healthyGpuSlots = 1;
		const box = agent([unhealthyGpuSlots, healthyGpuSlots], healthyGpuSlots);

		expect(activity.busySlots(box)).toBe(1);
		expect(activity.usableSlots(box)).toBe(healthyGpuSlots);
	});

	it('shows recent activity as one row per title run, and opens a run’s steps', async () => {
		const { board, api } = parts();
		const step = (eventId: string, at: string) => ({
			eventId,
			at,
			type: 'library.FileImported',
			severity: 'INFO',
			episodes: [],
			text: 'Imported',
			detail: '',
			milestone: true,
			titleId: 't1',
			titleName: 'Dune',
			topic: '',
			topicName: ''
		});
		vi.mocked(api.source.history).mockResolvedValue([
			step('E2', '2026-10-11T12:00:00Z'),
			step('E1', '2026-10-11T11:30:00Z')
		]);
		const activity = new ActivityBoard(true, board);
		await board.history.feed.load();

		expect(activity.recent).toHaveLength(1);
		activity.toggleRun(activity.recent[0].key);
		expect(activity.openRuns.has(activity.recent[0].key)).toBe(true);
	});

	it('counts the live work once every count loads, and is empty when nothing runs (HA04)', async () => {
		const { api, board } = parts([], {
			jobs: [job('j1', { state: JobState.ENCODING }), job('j2', { state: JobState.QUEUED })],
			counts: {},
			backlog: 0,
			skipped: {},
			total: 0
		});
		vi.mocked(api.downloads.list).mockResolvedValue([
			download('d1'),
			download('d2', { state: DownloadState.SEEDING })
		]);
		vi.mocked(api.agents.list).mockResolvedValue([agent([1]), { ...agent([1]), online: false }]);
		const activity = new ActivityBoard(true, board);
		expect(activity.liveNow).toBeUndefined();

		await Promise.all([board.downloads.load(), board.jobs.load(), board.agents.load()]);
		expect(activity.liveNow?.map((count) => count.label)).toEqual([
			'1 downloading',
			'1 GPU job',
			'1 agent online'
		]);

		board.downloads.downloads = [];
		board.jobs.jobs = [];
		expect(activity.liveNow).toEqual([]);
	});

	it('keeps the closed sheet so it slides out with its content', () => {
		const activity = new ActivityBoard(true, parts().board);

		activity.open(ActivitySheet.BLOCKLIST);
		expect(activity.sheetOpen).toBe(true);

		activity.close();
		expect(activity.sheetOpen).toBe(false);
		expect(activity.sheet).toBe(ActivitySheet.BLOCKLIST);
	});
});
