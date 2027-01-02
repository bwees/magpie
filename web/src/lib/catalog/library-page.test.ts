import { describe, expect, it, vi } from 'vitest';
import type { TitleResponse } from '$lib/sdk';
import type { ActivityFeeds } from '$lib/activity/feeds';
import { LiveEventType, Projection } from '$lib/activity/activity-source';
import { Stage } from '$lib/activity/pipeline';
import { LibraryEvent } from '$lib/library/library';
import type { LibraryFeeds } from '$lib/library/library-feeds';
import { FakeLive, settle } from '$lib/live/fake-live';
import { coverage, mediaFile, pipelineRow, title } from '$lib/testing/fixtures';
import { INDEXED_TITLES, LibraryPage, type LibraryEntry } from './library-page.svelte';
import { LibraryKind, LibrarySort, libraryPath, libraryQueryFrom } from './library-query';
import { MediaKind } from './title-page.svelte';

const MOVIES = [
	title({ id: 'bear', name: 'The Bear Movie', addedAt: '2026-03-01T00:00:00Z' }),
	title({
		id: 'amelie',
		name: 'Amélie',
		originalName: 'Le Fabuleux Destin',
		year: 2001,
		addedAt: '2026-01-01T00:00:00Z'
	}),
	title({ id: '9', name: '9', addedAt: '2026-02-01T00:00:00Z' })
];
const SERIES = [
	title({ id: 'severance', name: 'Severance', kind: MediaKind.SERIES, seasonCount: 2 }),
	title({
		id: 'silo',
		name: 'Silo',
		kind: MediaKind.SERIES,
		nextEpisode: { season: 2, number: 5, airDate: '2026-10-20' }
	})
];

function setup(overrides: { files?: LibraryFeeds['files']; movies?: TitleResponse[] } = {}) {
	const movies = overrides.movies ?? MOVIES;
	const stages = vi.fn<ActivityFeeds['stages']>(async (ids) =>
		ids.map((titleId) =>
			pipelineRow({ titleId, stage: titleId === '9' ? Stage.DOWNLOADING : Stage.AVAILABLE })
		)
	);
	const files =
		overrides.files ??
		vi.fn<LibraryFeeds['files']>(async () => [mediaFile({ title: 'bear', size: 900 })]);
	const page = new LibraryPage(
		async (kind) => (kind === MediaKind.MOVIE ? movies : SERIES),
		{ attention: vi.fn(), active: vi.fn(), recent: vi.fn(), stages, requestStages: vi.fn() },
		{
			files,
			coverage: async () => [
				coverage({ title: 'severance', episodesWanted: 9, episodesWithFile: 6, sizeBytes: 500 }),
				coverage({ title: 'silo', episodesWanted: 4, episodesWithFile: 4, sizeBytes: 100 })
			]
		}
	);
	return { page, stages, files };
}

const ids = (entries: LibraryEntry[]) => entries.map((entry) => entry.title.id);

describe('LibraryPage', () => {
	it('sorts movies and series in one list, without the article', async () => {
		const { page } = setup();
		await page.load();

		expect(page.sections.map(({ entries }) => ids(entries))).toEqual([
			['9', 'amelie', 'bear', 'severance', 'silo']
		]);
	});

	it('puts a long list under its letters', async () => {
		const more = Array.from({ length: INDEXED_TITLES }, (_, i) =>
			title({ id: `m${i}`, name: `The Matrix ${i}` })
		);
		const { page } = setup({ movies: [...MOVIES, ...more] });
		await page.load();

		expect(page.sections.map(({ letter }) => letter)).toEqual(['#', 'A', 'B', 'M', 'S']);
	});

	it('finds a title without its accent and opens the one that starts with the text', async () => {
		const { page } = setup();
		await page.load();

		page.find = 'amelie 2001';
		expect(ids(page.shown)).toEqual(['amelie']);
		page.find = 'b';
		expect(ids(page.shown)).toEqual(['amelie', 'bear']);
		expect(page.best?.title.id).toBe('bear');

		page.kind = LibraryKind.SERIES;
		expect(page.shown).toEqual([]);
		expect(page.elsewhere).toBe(2);
	});

	it('sorts by date and by size in one list', async () => {
		const { page } = setup();
		await page.load();

		page.kind = LibraryKind.MOVIE;
		page.sort = LibrarySort.ADDED;
		expect(page.sections.map(({ entries }) => ids(entries))).toEqual([['bear', '9', 'amelie']]);
		page.kind = LibraryKind.ALL;
		page.sort = LibrarySort.SIZE;
		expect(ids(page.shown).slice(0, 2)).toEqual(['bear', 'severance']);
	});

	it('lists the missing titles, but not one that downloads now or before the files load', async () => {
		const loaded = setup().page;
		await loaded.load();
		expect(loaded.incomplete.map(({ title, missing }) => [title.id, missing])).toEqual([
			['severance', 3],
			['amelie', 1]
		]);

		const waiting = setup({ files: () => new Promise(() => {}) }).page;
		void waiting.load();
		await settle();
		expect(ids(waiting.incomplete)).toEqual(['severance']);
	});

	it('shows the next episode until it airs, and no release of a movie with a file', async () => {
		const released = title({
			id: 'bear',
			releaseDates: { theatrical: null, digital: '2026-10-15', physical: null }
		});
		const { page } = setup({ movies: [released] });
		await page.load();

		expect(page.upcoming(Date.parse('2026-10-11'))).toMatchObject([{ what: 'S02E05' }]);
		expect(page.upcoming(Date.parse('2026-10-21'))).toEqual([]);
	});

	it('reads only the title that an event names', async () => {
		const { page, stages, files } = setup();
		await page.load();
		const live = new FakeLive();
		page.watch(live);

		live.emit(LiveEventType.PROJECTION_UPDATED, { projection: Projection.PIPELINE, title: '9' });
		await settle();
		expect(stages).toHaveBeenLastCalledWith(['9']);

		live.emit(LibraryEvent.FILE_IMPORTED, { title: 'amelie' });
		await settle();
		expect(files).toHaveBeenLastCalledWith(['amelie']);
	});
});

describe('library links', () => {
	it('keep the view and drop the defaults', () => {
		const query = { kind: LibraryKind.SERIES, sort: LibrarySort.SIZE, find: 'the wire' };
		const path = libraryPath(query);

		expect(libraryQueryFrom(new URL(path, 'http://magpie').searchParams)).toEqual(query);
		expect(libraryPath({ kind: LibraryKind.ALL, sort: LibrarySort.NAME, find: '' })).toBe(
			'/library'
		);
	});
});
