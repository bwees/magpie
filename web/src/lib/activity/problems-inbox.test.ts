import { describe, expect, it, vi } from 'vitest';
import { toast } from 'svelte-sonner';
import type { AttentionItemResponse } from '$lib/sdk';
import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
import type { IssuesApi } from '$lib/requests/issues-api';
import { IssueAction, IssueProblem } from '$lib/requests/issues';
import { Route } from '$lib/navigation/nav';
import { attentionItem, issue, media, request, title } from '$lib/testing/fixtures';
import { AttentionAction, AttentionKind, AttentionTier, SnoozeLength } from './attention';
import { AttentionList } from './attention-list.svelte';
import type { ActivityFeeds } from './feeds';
import {
	AGENTS_PATH,
	CONNECTIONS_PATH,
	ProblemsInbox,
	type ImportActions,
	type NeedsYouApi
} from './problems-inbox.svelte';

vi.mock('svelte-sonner', () => ({
	toast: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
}));

const NOW = Date.parse('2026-01-02T15:00:00Z');

function feeds(attention: ActivityFeeds['attention']): ActivityFeeds {
	return {
		attention,
		active: vi.fn(async () => []),
		recent: vi.fn(async () => []),
		stages: vi.fn(async () => []),
		requestStages: vi.fn(async () => [])
	};
}

function issuesApi(overrides: Partial<IssuesApi> = {}): IssuesApi {
	return {
		list: vi.fn(async () => ({ items: [], total: 0 })),
		thread: vi.fn(async () => ({ issue: issue(), comments: [] })),
		report: vi.fn(async () => issue()),
		comment: vi.fn(),
		act: vi.fn(async () => issue()),
		resolve: vi.fn(async () => issue()),
		removeWaitingImport: vi.fn(async () => undefined),
		...overrides
	} as IssuesApi;
}

function inbox(
	items: AttentionItemResponse[],
	api: Partial<NeedsYouApi> = {},
	options: { issues?: IssuesApi; imports?: ImportActions } = {}
) {
	const attention = vi.fn<ActivityFeeds['attention']>().mockResolvedValue(items);
	const list = new AttentionList(feeds(attention));
	const directory = new TitleDirectory(async (ids) =>
		ids.map((id) => title({ id, name: `Title ${id}` }))
	);
	const fullApi: NeedsYouApi = {
		searchAgain: vi.fn(async () => {}),
		request: vi.fn(async () => request({ kind: 'MOVIE', tmdbId: 7 })),
		media: vi.fn(async () => media({ name: 'Conclave' })),
		snooze: vi.fn(async () => undefined),
		mute: vi.fn(async () => undefined),
		dismiss: vi.fn(async () => undefined),
		restore: vi.fn(async () => undefined),
		resolved: vi.fn(async () => []),
		retryJob: vi.fn(async () => undefined),
		retryImport: vi.fn(async () => undefined),
		...api
	};
	const box = new ProblemsInbox({
		list,
		directory,
		api: fullApi,
		issues: options.issues ?? issuesApi(),
		imports: options.imports,
		now: () => NOW
	});
	return { list, attention, api: fullApi, box };
}

const pendingRequest = (id: string, ref: string) =>
	attentionItem({
		id,
		kind: AttentionKind.REQUEST_PENDING,
		ref,
		titleId: null,
		action: AttentionAction.APPROVE,
		cause: 'REQUEST',
		dismissible: false,
		mutable: false
	});

describe('ProblemsInbox', () => {
	it('splits problems into Needs you and Watching and folds requests into one row', async () => {
		const watching = attentionItem({ id: 'W1', tier: AttentionTier.WATCHING });
		const { list, box } = inbox([
			attentionItem(),
			pendingRequest('R-A', 'R1'),
			pendingRequest('R-B', 'R2'),
			watching
		]);
		await list.load();
		await box.resolve();

		expect(box.urgent.map((item) => item.id)).toEqual(['A1']);
		expect(box.watching.map((item) => item.id)).toEqual(['W1']);
		expect(box.requests).toEqual({
			count: 2,
			names: ['Conclave', 'Conclave'],
			href: Route.REQUESTS
		});
		expect(box.count).toBe(1);
		expect(list.count).toBe(1);
	});

	it('looks up each request once while a lookup is in progress', async () => {
		const { list, api, box } = inbox([pendingRequest('R-A', 'R1'), pendingRequest('R-B', 'R2')]);
		await list.load();
		await Promise.all([box.resolve(), box.resolve()]);
		expect(api.request).toHaveBeenCalledTimes(2);
	});

	it('names each row by its title, its subject, or its kind', async () => {
		const { list, box } = inbox([
			attentionItem(),
			attentionItem({
				id: 'A3',
				kind: AttentionKind.AGENT_OFFLINE,
				ref: 'G1',
				titleId: null,
				subject: 'basement-gpu',
				action: AttentionAction.VIEW_AGENT
			}),
			attentionItem({ id: 'A4', kind: AttentionKind.SERVICE_DOWN, titleId: null })
		]);
		await list.load();
		await box.resolve();
		expect(box.urgent.map((item) => box.subject(item))).toEqual([
			'Title T1',
			'basement-gpu',
			'Connections'
		]);
	});

	it('offers the action that matches a subtitle issue, not a re-grab', async () => {
		const item = attentionItem({
			kind: AttentionKind.ISSUE_OPEN,
			ref: 'I1',
			action: AttentionAction.RERUN_SUBTITLES,
			dismissible: false
		});
		const act = vi.fn(async () => issue());
		const { list, box } = inbox([item], {}, { issues: issuesApi({ act }) });
		await list.load();

		const button = box.button(item);
		expect(button.label).toBe('Re-run subtitles');
		await button.run?.();
		expect(act).toHaveBeenCalledWith('I1', IssueAction.RERUN_SUBTITLES);
	});

	it("re-grabs a video issue's file and refetches the list", async () => {
		const item = attentionItem({
			kind: AttentionKind.ISSUE_OPEN,
			ref: 'I1',
			action: AttentionAction.REGRAB
		});
		const act = vi.fn(async () => issue());
		const { list, box, attention } = inbox([item], {}, { issues: issuesApi({ act }) });
		await list.load();

		await box.button(item).run?.();

		expect(act).toHaveBeenCalledWith('I1', IssueAction.REGRAB);
		expect(attention).toHaveBeenCalledTimes(2);
	});

	it('holds a re-grab back while a download waits for mapping', async () => {
		const item = attentionItem({
			kind: AttentionKind.ISSUE_OPEN,
			ref: 'I1',
			action: AttentionAction.REGRAB
		});
		const waiting = Object.assign(new Error('conflict'), {
			status: 409,
			data: {
				type: IssueProblem.IMPORT_WAITING,
				detail: 'X is waiting',
				instance: '/api/library/imports/D1'
			}
		});
		const { list, box } = inbox(
			[item],
			{},
			{
				issues: issuesApi({ act: vi.fn(async () => Promise.reject(waiting)) })
			}
		);
		await list.load();

		await box.button(item).run?.();

		expect(box.fix.held?.download.downloadId).toBe('D1');
	});

	it('searches again for a title with no accepted release', async () => {
		const item = attentionItem();
		const { list, box, api } = inbox([item]);
		await list.load();
		await box.resolve();
		const button = box.button(item);
		expect(button.label).toBe('Search now');
		await button.run?.();
		expect(api.searchAgain).toHaveBeenCalledWith('T1', 'Title T1');
	});

	it('retries a failed job and a stopped import through their owners', async () => {
		const job = attentionItem({
			id: 'J',
			kind: AttentionKind.TRANSCODE_FAILED,
			action: AttentionAction.RETRY,
			jobId: 'JOB1'
		});
		const imp = attentionItem({
			id: 'I',
			kind: AttentionKind.IMPORT_STOPPED,
			ref: 'D1',
			action: AttentionAction.RETRY_IMPORT
		});
		const { list, box, api } = inbox([job, imp]);
		await list.load();

		await box.button(job).run?.();
		await box.button(imp).run?.();

		expect(api.retryJob).toHaveBeenCalledWith('JOB1');
		expect(api.retryImport).toHaveBeenCalledWith('D1');
	});

	it('maps files in place on Activity and links to Activity elsewhere', async () => {
		const item = attentionItem({
			kind: AttentionKind.IMPORT_STOPPED,
			ref: 'D1',
			action: AttentionAction.MAP_FILES
		});
		const imports: ImportActions = { mapFiles: vi.fn(), removeAndBlocklist: vi.fn() };
		const onHome = inbox([item]);
		const onActivity = inbox([item], {}, { imports });

		expect(onHome.box.button(item).href).toContain(Route.ACTIVITY);
		await onActivity.box.button(item).run?.();
		expect(imports.mapFiles).toHaveBeenCalledWith('D1');
		expect(onActivity.box.canRemove(item)).toBe(true);
		expect(onHome.box.canRemove(item)).toBe(false);
	});

	it('links agent, connection and title items to where they are fixed', () => {
		const { box } = inbox([]);
		expect(box.button(attentionItem({ action: AttentionAction.VIEW_AGENT })).href).toBe(
			AGENTS_PATH
		);
		expect(box.button(attentionItem({ action: AttentionAction.OPEN_SETTINGS })).href).toBe(
			CONNECTIONS_PATH
		);
		expect(box.button(attentionItem({ action: AttentionAction.OPEN_TITLE })).href).toBe(
			'/titles/T1'
		);
	});

	it('dismisses one problem, refetches, and restores it on Undo', async () => {
		const { list, box, api, attention } = inbox([attentionItem()]);
		await list.load();
		attention.mockResolvedValue([]);

		await box.dismiss(attentionItem());

		expect(api.dismiss).toHaveBeenCalledWith('A1');
		expect(list.items).toEqual([]);
		const [, options] = vi.mocked(toast).mock.calls.at(-1)!;
		(options?.action as unknown as { onClick: () => void }).onClick();
		expect(api.restore).toHaveBeenCalledWith('A1');
	});

	it('never dismisses a request or an issue', async () => {
		const item = pendingRequest('R-A', 'R1');
		const { list, box, api } = inbox([item]);
		await list.load();

		await box.dismiss(item);

		expect(api.dismiss).not.toHaveBeenCalled();
	});

	it('snoozes for the chosen length and mutes a title', async () => {
		const { list, box, api } = inbox([attentionItem()]);
		await list.load();

		await box.snooze(attentionItem(), SnoozeLength.WEEK);
		await box.mute(attentionItem());

		expect(api.snooze).toHaveBeenCalledWith('A1', SnoozeLength.WEEK);
		expect(api.mute).toHaveBeenCalledWith('A1');
	});

	it('keeps the row and shows an error when a dismissal fails', async () => {
		const { list, box } = inbox([attentionItem()], {
			dismiss: vi.fn(async () => Promise.reject(new Error('down')))
		});
		await list.load();

		await box.dismiss(attentionItem());

		expect(toast.error).toHaveBeenCalled();
		expect(list.items).toHaveLength(1);
	});

	it('lists what resolved since the start of today', async () => {
		const resolved = vi.fn<NeedsYouApi['resolved']>(async () => [
			attentionItem({
				id: 'X',
				kind: AttentionKind.SERVICE_DOWN,
				titleId: null,
				subject: 'qBittorrent'
			})
		]);
		const { box } = inbox([], { resolved });

		await box.loadResolved();

		const since = new Date(resolved.mock.calls[0][0]);
		expect(since.getHours()).toBe(0);
		expect(box.resolvedToday).toEqual(['qBittorrent']);
	});

	it("lists one title's open problems for the banner on its page", async () => {
		const { list, box } = inbox([
			attentionItem(),
			attentionItem({ id: 'A2', titleId: 'T2' }),
			attentionItem({ id: 'A3', tier: AttentionTier.WATCHING }),
			pendingRequest('R-A', 'R1')
		]);
		await list.load();
		expect(box.forTitle('T1').map((item) => item.id)).toEqual(['A1', 'A3']);
	});

	it('opens and closes the Watching group', () => {
		const { box } = inbox([]);
		expect(box.watchingOpen).toBe(false);
		box.toggleWatching();
		expect(box.watchingOpen).toBe(true);
	});
});
