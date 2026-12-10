import { describe, expect, it, vi } from 'vitest';
import type { StorageGroupResponse, StorageResponse, StorageTitleResponse } from '$lib/sdk';
import { MediaKind } from '$lib/library/library';
import { LoadStatus } from '$lib/load-status';
import {
	Selection,
	StorageManager,
	deletedMessage,
	type StorageApi
} from './storage-manager.svelte';
import {
	DeleteMode,
	StorageSection,
	SuggestionReason,
	alsoReasons,
	diskShares,
	formatLastWatched,
	formatStorageSize,
	scopeOf,
	sectionsFor,
	seasonsSummary,
	suggestionSummary,
	unitsOf
} from './storage';

const GIB = 1024 ** 3;
const NOW = Date.parse('2026-11-29T12:00:00Z');
const AT = '2026-01-01T00:00:00Z';

function group(change: Partial<StorageGroupResponse> = {}): StorageGroupResponse {
	return {
		season: null,
		files: ['F1'],
		sizeBytes: GIB,
		durationSeconds: 3600,
		importedAt: AT,
		episodes: 0,
		episodesWatched: 0,
		monitored: true,
		watch: { started: false, lastPlayedAt: null, plays: 0, viewers: 0 },
		reasons: [],
		kept: false,
		...change
	};
}

function movie(id: string, change: Partial<StorageGroupResponse> = {}): StorageTitleResponse {
	return {
		title: id,
		name: `Movie ${id}`,
		kind: MediaKind.MOVIE,
		year: 2020,
		totals: group(change),
		seasons: []
	};
}

function series(id: string, seasons: Partial<StorageGroupResponse>[]): StorageTitleResponse {
	const groups = seasons.map((change, i) =>
		group({ season: i + 1, files: [`${id}-S${i + 1}`], ...change })
	);
	const sizeBytes = groups.reduce((total, g) => total + g.sizeBytes, 0);
	return {
		title: id,
		name: `Show ${id}`,
		kind: MediaKind.SERIES,
		year: 2020,
		totals: group({ sizeBytes, files: groups.flatMap((g) => g.files) }),
		seasons: groups
	};
}

function overview(titles: StorageTitleResponse[]): StorageResponse {
	return {
		disks: [],
		titles,
		sync: {
			running: false,
			startedAt: null,
			syncedAt: AT,
			error: '',
			playedPaths: 1,
			matchedPaths: 1,
			trusted: true
		},
		thresholds: { neverWatchedDays: 90, staleDays: 180, finishedSeasonDays: 60, largeGbPerHour: 10 }
	};
}

function fakeApi(titles: StorageTitleResponse[]): StorageApi {
	return {
		load: vi.fn(async () => overview(titles)),
		sync: vi.fn(async () => ({ ...overview(titles).sync, running: true })),
		keep: vi.fn(async () => undefined),
		deleteFiles: vi.fn(async () => undefined),
		unmonitor: vi.fn(async () => undefined),
		removeTitle: vi.fn(async () => undefined)
	};
}

const seasonsOf = (titleId: string, seasons: number[]) => ({
	titleId,
	seasons,
	wholeSeries: false
});
const wholeOf = (titleId: string) => ({ titleId, seasons: [], wholeSeries: true });
const movieOf = (titleId: string) => ({ titleId, seasons: [], wholeSeries: false });

const quiet = { success: vi.fn(), error: vi.fn() };

describe('sectionsFor', () => {
	it('puts each unit in its first suggestion, kept ones last', () => {
		const titles = [
			movie('never', { reasons: [SuggestionReason.NEVER_WATCHED, SuggestionReason.LARGE] }),
			movie('stale', { reasons: [SuggestionReason.STALE] }),
			movie('kept', { reasons: [SuggestionReason.STALE], kept: true }),
			movie('large', { reasons: [SuggestionReason.LARGE] }),
			series('show', [
				{ reasons: [SuggestionReason.STALE, SuggestionReason.FINISHED_SEASON] },
				{ reasons: [SuggestionReason.FINISHED_SEASON] }
			])
		];

		const got = sectionsFor(titles, '').map((view) => [
			view.section,
			view.units.map((unit) => unit.key)
		]);
		expect(got).toEqual([
			[StorageSection.NEVER_WATCHED, ['never']],
			[StorageSection.STALE, ['stale', 'show:1']],
			[StorageSection.FINISHED_SEASON, ['show:2']],
			[StorageSection.OTHER, ['large']],
			[StorageSection.KEPT, ['kept']]
		]);
	});

	it('orders titles by the size they take in the section and filters by name', () => {
		const titles = [movie('small'), movie('big', { sizeBytes: 5 * GIB }), movie('other')];

		expect(sectionsFor(titles, '')[0].rows.map((row) => row.title.title)).toEqual([
			'big',
			'small',
			'other'
		]);
		expect(sectionsFor(titles, 'BIG')[0].rows.map((row) => row.title.title)).toEqual(['big']);
	});

	it('sums only the suggestion sections for the summary', () => {
		const titles = [
			movie('never', { reasons: [SuggestionReason.NEVER_WATCHED], sizeBytes: 2 * GIB }),
			movie('stale', { reasons: [SuggestionReason.STALE] }),
			movie('other')
		];
		const summary = suggestionSummary(titles);
		expect(summary.sizeBytes).toBe(3 * GIB);
		expect(summary.units).toBe(2);
		expect(summary.sections.map((view) => view.section)).toEqual([
			StorageSection.NEVER_WATCHED,
			StorageSection.STALE
		]);
	});

	it('leaves out the reason that the section already names', () => {
		const title = movie('m', {
			reasons: [SuggestionReason.NEVER_WATCHED, SuggestionReason.LARGE]
		});
		expect(alsoReasons(StorageSection.NEVER_WATCHED, unitsOf(title))).toEqual([
			SuggestionReason.LARGE
		]);
	});

	it('scopes the chosen seasons, and the whole series only on request', () => {
		const show = series('s', [{}, {}]);
		expect(scopeOf(show, unitsOf(show))).toEqual({
			titleId: 's',
			seasons: [1, 2],
			wholeSeries: false
		});
		expect(scopeOf(show, unitsOf(show), true)).toEqual({
			titleId: 's',
			seasons: [],
			wholeSeries: true
		});
	});
});

describe('formatting', () => {
	it('shortens consecutive seasons to a range', () => {
		const show = series('s', [{}, {}, {}, {}]);
		expect(seasonsSummary(unitsOf(show).slice(0, 3))).toBe('S01–S03');
		expect(seasonsSummary([unitsOf(show)[0], unitsOf(show)[3]])).toBe('S01, S04');
		expect(seasonsSummary(unitsOf(show).slice(0, 2))).toBe('S01, S02');
	});

	it('says never, watched or how long ago', () => {
		const unwatched = { started: false, lastPlayedAt: null, plays: 0, viewers: 0 };
		expect(formatLastWatched(unwatched, NOW)).toBe('Never');
		expect(formatLastWatched({ ...unwatched, started: true }, NOW)).toBe('Watched');
		expect(
			formatLastWatched({ ...unwatched, started: true, lastPlayedAt: '2026-08-29T12:00:00Z' }, NOW)
		).toBe('3 months ago');
	});

	it('shows terabytes from a terabyte up', () => {
		expect(formatStorageSize(1.5 * 1024 * GIB)).toBe('1.5 TB');
		expect(formatStorageSize(2 * GIB)).toBe('2.0 GB');
	});

	it('splits a disk into Magpie, other and free', () => {
		const shares = diskShares({
			paths: ['/media'],
			totalBytes: 100,
			freeBytes: 40,
			magpieBytes: 50,
			error: ''
		});
		expect(shares).toEqual({ magpie: 0.5, other: 0.1, otherBytes: 10, usedBytes: 60 });
	});
});

describe('StorageManager', () => {
	async function loaded(titles: StorageTitleResponse[]) {
		const api = fakeApi(titles);
		const manager = new StorageManager(api, quiet);
		await manager.load();
		return { api, manager };
	}

	it('loads the overview', async () => {
		const { manager } = await loaded([movie('m')]);
		expect(manager.status).toBe(LoadStatus.READY);
		expect(manager.sections).toHaveLength(1);
	});

	it('selects a whole row, then clears it', async () => {
		const show = series('s', [{}, { sizeBytes: 2 * GIB }]);
		const { manager } = await loaded([show]);
		const units = unitsOf(show);

		manager.toggleSelection([units[0]]);
		expect(manager.selectionOf(units)).toBe(Selection.SOME);
		manager.toggleSelection(units);
		expect(manager.selectionOf(units)).toBe(Selection.ALL);
		expect(manager.selectedBytes).toBe(3 * GIB);
		manager.toggleSelection(units);
		expect(manager.selectionOf(units)).toBe(Selection.NONE);
	});

	it('unmonitors chosen seasons before deleting their files', async () => {
		const show = series('s', [{}, {}, {}]);
		const { api, manager } = await loaded([show]);
		manager.toggleSelection(unitsOf(show).slice(0, 2));

		expect(manager.wholeTitlesSelected).toBe(false);
		manager.askDelete();
		await manager.confirmDelete();

		expect(api.unmonitor).toHaveBeenCalledWith(seasonsOf('s', [1, 2]));
		expect(api.deleteFiles).toHaveBeenCalledWith(['s-S1', 's-S2']);
		expect(manager.selected.size).toBe(0);
		expect(manager.confirming).toBe(false);
	});

	// LB01: every season with files is selected, but a later season has wanted episodes and no files.
	it('unmonitors only the selected seasons when every season with files is selected', async () => {
		const show = series('s', [{}]);
		const { api, manager } = await loaded([show]);
		manager.toggleSelection(unitsOf(show));
		manager.askDelete();
		await manager.confirmDelete();

		expect(api.unmonitor).toHaveBeenCalledWith(seasonsOf('s', [1]));
		expect(api.unmonitor).not.toHaveBeenCalledWith(wholeOf('s'));
	});

	it('unmonitors the whole series only when the admin chooses it', async () => {
		const show = series('s', [{}]);
		const { api, manager } = await loaded([show]);
		manager.toggleSelection(unitsOf(show));
		manager.askDelete();
		expect(manager.stopWholeSeries).toBe(false);
		manager.stopWholeSeries = true;
		await manager.confirmDelete();

		expect(api.unmonitor).toHaveBeenCalledWith(wholeOf('s'));
	});

	it('unmonitors a movie before deleting its files', async () => {
		const { api, manager } = await loaded([movie('m')]);
		manager.toggleSelection(unitsOf(manager.overview!.titles[0]));
		await manager.confirmDelete();

		expect(api.unmonitor).toHaveBeenCalledWith(movieOf('m'));
		expect(api.deleteFiles).toHaveBeenCalledWith(['F1']);
	});

	it('removes whole titles when asked', async () => {
		const { api, manager } = await loaded([movie('m')]);
		manager.toggleSelection(unitsOf(manager.overview!.titles[0]));
		manager.askDelete();
		manager.deleteMode = DeleteMode.REMOVE_TITLES;
		await manager.confirmDelete();

		expect(api.removeTitle).toHaveBeenCalledWith('m');
		expect(api.deleteFiles).not.toHaveBeenCalled();
	});

	it('only claims space is freed once the files are gone', () => {
		expect(deletedMessage(DeleteMode.STOP_MONITORING, GIB, 1)).toBe('Freed 1.0 GB');
		expect(deletedMessage(DeleteMode.REMOVE_TITLES, GIB, 2)).toBe(
			'Removing 2 titles; 1.0 GB of files are deleted in the background'
		);
	});

	it('falls back to unmonitoring when part of a title is selected', async () => {
		const show = series('s', [{}, {}]);
		const { api, manager } = await loaded([show]);
		manager.toggleSelection([unitsOf(show)[0]]);
		manager.deleteMode = DeleteMode.REMOVE_TITLES;
		await manager.confirmDelete();

		expect(api.removeTitle).not.toHaveBeenCalled();
		expect(api.unmonitor).toHaveBeenCalledWith(seasonsOf('s', [1]));
	});

	// LB07: the row holds season 1 only; season 2 is in another section.
	it('keeps only the seasons of its row, and offers Undo', async () => {
		const show = series('s', [{}, {}]);
		const api = fakeApi([show]);
		const undo = vi.fn();
		const manager = new StorageManager(api, quiet, undo);
		await manager.load();

		await manager.keep([unitsOf(show)[0]]);
		expect(api.keep).toHaveBeenCalledWith(seasonsOf('s', [1]), true);
		expect(undo).toHaveBeenCalledOnce();

		const [, onUndo] = undo.mock.calls[0];
		await onUndo();
		expect(api.keep).toHaveBeenLastCalledWith(seasonsOf('s', [1]), false);
	});

	it('keeps a movie', async () => {
		const { api, manager } = await loaded([movie('m')]);
		await manager.keep(unitsOf(manager.overview!.titles[0]));
		expect(api.keep).toHaveBeenCalledWith(movieOf('m'), true);
	});

	// LB07: Show again on one season of a kept series leaves the other seasons kept.
	it('shows one season of a kept series again', async () => {
		const show = series('s', [{ kept: true }, { kept: true }]);
		show.totals.kept = true;
		const { api, manager } = await loaded([show]);

		await manager.showAgain([unitsOf(show)[0]]);
		expect(api.keep).toHaveBeenCalledWith(seasonsOf('s', [1]), false);
	});

	it('shows a whole kept series again', async () => {
		const show = series('s', [{ kept: true }, { kept: true }]);
		show.totals.kept = true;
		const { api, manager } = await loaded([show]);

		await manager.showAgain(unitsOf(show));
		expect(api.keep).toHaveBeenCalledWith(wholeOf('s'), false);
	});

	it('reports a sync that started', async () => {
		vi.useFakeTimers();
		try {
			const { api, manager } = await loaded([movie('m')]);
			await manager.sync();
			expect(api.sync).toHaveBeenCalled();
			expect(manager.syncing).toBe(true);
		} finally {
			vi.useRealTimers();
		}
	});
});
