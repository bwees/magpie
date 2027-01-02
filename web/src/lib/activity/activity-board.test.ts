import { describe, expect, it, vi } from 'vitest';
import type { AgentResponse, DownloadResponse, JobListResponse } from '$lib/sdk';
import { BlocklistManager } from '$lib/downloads/blocklist-manager.svelte';
import { DownloadsManager } from '$lib/downloads/downloads-manager.svelte';
import { AgentsManager } from '$lib/transcode/agents-manager.svelte';
import { GpuJobsManager } from '$lib/transcode/gpu-jobs-manager.svelte';
import type { LiveEvents } from './activity-source';
import { ActivityBoard, ActivitySheet, type BoardParts } from './activity-board.svelte';
import { HistoryCategory } from './event-kinds';
import { Severity } from './pipeline';
import { HistoryPage, type HistorySource } from './history-page.svelte';

const quietLive = (): LiveEvents => ({ on: () => () => {}, onReset: () => () => {} });

const notifier = () => ({ success: vi.fn(), error: vi.fn() });

function parts() {
	const jobs: JobListResponse = { jobs: [], counts: {}, backlog: 0, skipped: {}, total: 0 };
	const source: HistorySource = { history: vi.fn(async () => []) };
	const api = {
		downloads: { list: vi.fn(async (): Promise<DownloadResponse[]> => []), remove: vi.fn() },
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
		jobs: new GpuJobsManager(api.jobs, notifier()),
		agents: new AgentsManager(api.agents, notifier()),
		blocklist: new BlocklistManager(api.blocklist, notifier()),
		history: new HistoryPage(source, { category: HistoryCategory.ALL, search: '' })
	};
	return { api, board };
}

describe('ActivityBoard', () => {
	it('loads only downloads for a file manager', async () => {
		const { api, board } = parts();
		const stop = new ActivityBoard(false, board).start(quietLive());
		await vi.waitFor(() => expect(api.downloads.list).toHaveBeenCalled());
		stop();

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

		expect(api.jobs.list).toHaveBeenCalled();
		expect(api.agents.list).toHaveBeenCalled();
		expect(api.blocklist.list).toHaveBeenCalled();
	});

	it('shows the newest runs as recent activity', async () => {
		const { board, api } = parts();
		const step = (eventId: string, at: string) => ({
			eventId,
			at,
			type: 'library.FileImported',
			severity: Severity.INFO,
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
		await board.history.load();

		expect(activity.recent).toHaveLength(1);
	});

	it('names each source of work that failed, and is down only when everything failed', async () => {
		const { board, api } = parts();
		const activity = new ActivityBoard(true, board);
		api.jobs.list.mockRejectedValueOnce(new Error('down'));
		await activity.load();

		expect(activity.failedWork.map((failed) => failed.what)).toEqual(['GPU jobs']);
		expect(activity.down).toBe(false);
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
