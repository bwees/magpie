import { describe, expect, it, vi } from 'vitest';
import { CatalogEvent, TitleSort, type TitleLister } from '$lib/catalog/library-titles';
import { MediaKind } from '$lib/catalog/title-page.svelte';
import { LibraryEvent } from '$lib/library/library';
import { CoverageSort, type LibraryFeeds } from '$lib/library/library-feeds';
import { LoadStatus } from '$lib/load-status';
import { FakeLive, settle } from '$lib/live/fake-live';
import { coverage, title } from '$lib/testing/fixtures';
import {
	SeriesStatus,
	TvFilter,
	TvPage,
	TvSort,
	episodeCoverage,
	missingEpisodes
} from './tv-page.svelte';

const EPISODE_SIZE = 1000;

const COMPLETE = title({
	id: 'S1',
	kind: MediaKind.SERIES,
	seriesStatus: SeriesStatus.ENDED,
	wantedEpisodeCount: 10
});
const BEHIND = title({
	id: 'S2',
	kind: MediaKind.SERIES,
	seriesStatus: SeriesStatus.CONTINUING,
	wantedEpisodeCount: 19
});
const SERIES = [COMPLETE, BEHIND];

const COVERAGE = [
	coverage({
		title: 'S1',
		episodesWanted: 10,
		episodesWithFile: 10,
		episodesAvailable: 10,
		sizeBytes: 10 * EPISODE_SIZE
	}),
	coverage({
		title: 'S2',
		episodesWanted: 19,
		episodesWithFile: 14,
		episodesAvailable: 12,
		sizeBytes: 14 * EPISODE_SIZE
	})
];

function setup(
	lister: TitleLister = vi.fn<TitleLister>(async () => SERIES),
	read: LibraryFeeds['coverage'] = vi.fn<LibraryFeeds['coverage']>(async () => COVERAGE)
) {
	return new TvPage(lister, { files: vi.fn(), coverage: read });
}

describe('TV page', () => {
	it('counts missing episodes, filters by chip and totals the size', async () => {
		const page = setup();
		await page.load();
		const [complete, behind] = page.rows;
		expect(missingEpisodes(complete)).toBe(0);
		expect(missingEpisodes(behind)).toBe(5);
		expect(page.count(TvFilter.MISSING_EPISODES)).toBe(1);
		expect(page.count(TvFilter.CONTINUING)).toBe(1);
		expect(page.count(TvFilter.ENDED)).toBe(1);
		expect(page.totalSize).toBe(24 * EPISODE_SIZE);

		page.select(TvFilter.MISSING_EPISODES);
		expect(page.shown.map((row) => row.title.id)).toEqual(['S2']);
	});

	it('never counts files of unwanted episodes as negative missing', () => {
		const row = {
			title: title({ wantedEpisodeCount: 2 }),
			coverage: coverage({ episodesWanted: 2, episodesWithFile: 5 })
		};
		expect(missingEpisodes(row)).toBe(0);
	});

	// LB03: Catalog's count and Library's count disagree; the row and the filter use Library's wanted count.
	it('counts missing episodes against the coverage wanted count', async () => {
		const stale = title({ id: 'S3', kind: MediaKind.SERIES, wantedEpisodeCount: 4 });
		const page = setup(
			async () => [stale],
			async () => [coverage({ title: 'S3', episodesWanted: 5, episodesWithFile: 4 })]
		);
		await page.load();
		expect(missingEpisodes(page.rows[0])).toBe(1);
		expect(episodeCoverage(page.rows[0])).toEqual({ have: 4, wanted: 5 });
		expect(page.count(TvFilter.MISSING_EPISODES)).toBe(1);
	});

	// LB09: Missing episodes must not say "no match" while coverage loads.
	it('shows a loading state for a filter until coverage arrives', async () => {
		const page = setup(undefined, () => new Promise(() => {}));
		void page.load();
		await settle();

		page.select(TvFilter.MISSING_EPISODES);
		expect(page.results.status).toBe(LoadStatus.LOADING);
		expect(page.results.empty).toBe(false);
		page.select(TvFilter.ENDED);
		expect(page.results.status).toBe(LoadStatus.READY);
	});

	it('sorts on the server by the chosen sort', async () => {
		const lister = vi.fn<TitleLister>(async () => SERIES);
		const page = setup(lister);
		await page.load();
		await page.sortBy(TvSort.NEXT_AIRING);
		expect(lister).toHaveBeenLastCalledWith(MediaKind.SERIES, TitleSort.NEXT_AIRING);
	});

	it('puts the most missing episodes first with the Missing sort', async () => {
		const read = vi.fn<LibraryFeeds['coverage']>(async () => [...COVERAGE].reverse());
		const page = setup(undefined, read);
		await page.load();
		await page.sortBy(TvSort.MISSING);
		expect(read).toHaveBeenLastCalledWith(['S1', 'S2'], CoverageSort.MISSING);
		expect(page.shown.map((row) => row.title.id)).toEqual(['S2', 'S1']);
		expect(page.results.status).toBe(LoadStatus.READY);
	});

	it('moves an updated series to its place with the Missing sort', async () => {
		const read = vi.fn<LibraryFeeds['coverage']>(async () => [...COVERAGE].reverse());
		const page = setup(undefined, read);
		const live = new FakeLive();
		await page.sortBy(TvSort.MISSING);
		await page.load();
		page.watch(live);

		read.mockResolvedValueOnce([
			coverage({ title: 'S1', episodesWanted: 10, episodesWithFile: 0 })
		]);
		live.emit(LibraryEvent.FILE_DELETED, { title: 'S1' });
		await settle();

		expect(page.shown.map((row) => row.title.id)).toEqual(['S1', 'S2']);
	});

	it('keeps the series when coverage fails, with its own error', async () => {
		const page = setup(undefined, async () => Promise.reject(new Error('down')));
		await page.load();
		expect(page.series.status).toBe(LoadStatus.READY);
		expect(page.coverage.status).toBe(LoadStatus.ERROR);
		expect(page.rows).toHaveLength(2);
	});

	it('shows the empty state and the series error', async () => {
		const empty = setup(async () => []);
		await empty.load();
		expect(empty.series.empty).toBe(true);

		const failing = setup(async () => Promise.reject(new Error('down')));
		await failing.load();
		expect(failing.series.status).toBe(LoadStatus.ERROR);
	});

	it('refreshes one series’ coverage when Jellyfin confirms an episode, and the list on catalog events', async () => {
		const lister = vi.fn<TitleLister>(async () => SERIES);
		const read = vi.fn<LibraryFeeds['coverage']>(async () => COVERAGE);
		const page = setup(lister, read);
		const live = new FakeLive();
		await page.load();
		page.watch(live);

		read.mockResolvedValueOnce([
			coverage({
				title: 'S2',
				episodesWanted: 19,
				episodesWithFile: 15,
				sizeBytes: 15 * EPISODE_SIZE
			})
		]);
		live.emit(LibraryEvent.ITEM_AVAILABLE, { title: 'S2', episodes: ['E15'] });
		await settle();
		expect(read).toHaveBeenLastCalledWith(['S2'], undefined);
		expect(missingEpisodes(page.rows[1])).toBe(4);

		live.emit(CatalogEvent.EPISODES_ANNOUNCED, { title: 'S2' });
		await settle();
		expect(lister).toHaveBeenCalledTimes(2);
	});
});
