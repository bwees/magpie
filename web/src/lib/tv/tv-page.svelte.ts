import type { TitleCoverageResponse, TitleResponse } from '$lib/sdk';
import { DataBlock, type DataBlockState } from '$lib/data-block.svelte';
import type { LiveEvents } from '$lib/activity/activity-source';
import {
	CATALOG_EVENTS,
	LibraryLayout,
	SDK_TITLE_LISTER,
	TitleSort,
	type TitleLister
} from '$lib/catalog/library-titles';
import { MediaKind } from '$lib/catalog/title-page.svelte';
import { LibraryEvent } from '$lib/library/library';
import {
	CoverageSort,
	SDK_LIBRARY_FEEDS,
	byMissing,
	missingOf,
	type LibraryFeeds
} from '$lib/library/library-feeds';
import { filterResults, type BlockView } from '$lib/load-status';

/** Mirrors the Go `catalog.SeriesStatus*` values. */
export enum SeriesStatus {
	CONTINUING = 'CONTINUING',
	ENDED = 'ENDED'
}

export const SERIES_STATUS_LABELS: Record<string, string> = {
	[SeriesStatus.CONTINUING]: 'Continuing',
	[SeriesStatus.ENDED]: 'Ended'
};

export enum TvFilter {
	ALL = 'ALL',
	MISSING_EPISODES = 'MISSING_EPISODES',
	CONTINUING = 'CONTINUING',
	ENDED = 'ENDED'
}

export const TV_FILTERS: TvFilter[] = Object.values(TvFilter);

export const FILTER_LABELS: Record<TvFilter, string> = {
	[TvFilter.ALL]: 'All',
	[TvFilter.MISSING_EPISODES]: 'Missing episodes',
	[TvFilter.CONTINUING]: 'Continuing',
	[TvFilter.ENDED]: 'Ended'
};

/** Catalog's sorts, and Library's Missing sort. */
export enum TvSort {
	NAME = 'NAME',
	ADDED = 'ADDED',
	YEAR = 'YEAR',
	NEXT_AIRING = 'NEXT_AIRING',
	MISSING = 'MISSING'
}

export const TV_SORTS: TvSort[] = Object.values(TvSort);

export const SORT_LABELS: Record<TvSort, string> = {
	[TvSort.NAME]: 'Title',
	[TvSort.ADDED]: 'Recently added',
	[TvSort.YEAR]: 'Year',
	[TvSort.NEXT_AIRING]: 'Next airing',
	[TvSort.MISSING]: 'Most missing'
};

/** The Catalog sort for each TV sort. Missing lists by name, then Library orders the rows. */
const TITLE_SORTS: Record<TvSort, TitleSort> = {
	[TvSort.NAME]: TitleSort.NAME,
	[TvSort.ADDED]: TitleSort.ADDED,
	[TvSort.YEAR]: TitleSort.YEAR,
	[TvSort.NEXT_AIRING]: TitleSort.NEXT_AIRING,
	[TvSort.MISSING]: TitleSort.NAME
};

/** Library events that change a series' coverage; each names its title. */
const COVERAGE_EVENTS: string[] = [
	LibraryEvent.FILE_IMPORTED,
	LibraryEvent.FILE_DELETED,
	LibraryEvent.ITEM_AVAILABLE
];

/** One series with its coverage, once Library answered. */
export interface SeriesRow {
	title: TitleResponse;
	coverage?: TitleCoverageResponse;
}

/** Wanted episodes with a file, of Library's wanted count, so the caption and the filter agree. */
export function episodeCoverage(row: SeriesRow): { have: number; wanted: number } {
	return {
		have: row.coverage?.episodesWithFile ?? 0,
		wanted: row.coverage?.episodesWanted ?? row.title.wantedEpisodeCount
	};
}

/** Wanted episodes without a file. Files of unwanted episodes never make it negative. */
export function missingEpisodes(row: SeriesRow): number {
	return row.coverage ? missingOf(row.coverage) : 0;
}

export function matchesFilter(row: SeriesRow, filter: TvFilter): boolean {
	switch (filter) {
		case TvFilter.MISSING_EPISODES:
			return row.coverage !== undefined && missingEpisodes(row) > 0;
		case TvFilter.CONTINUING:
			return row.title.seriesStatus === SeriesStatus.CONTINUING;
		case TvFilter.ENDED:
			return row.title.seriesStatus === SeriesStatus.ENDED;
		default:
			return true;
	}
}

/** The TV page: Catalog's series with Library's coverage, the filter chips, the sort and the layout. */
export class TvPage {
	filter = $state(TvFilter.ALL);
	sort = $state(TvSort.NAME);
	layout = $state(LibraryLayout.GRID);

	readonly series: DataBlock<TitleResponse[]>;
	/** In the server's order: by missing episodes for the Missing sort. */
	readonly coverage: DataBlock<TitleCoverageResponse[]>;

	readonly rows: SeriesRow[];
	readonly shown: SeriesRow[];
	readonly totalSize: number;

	readonly #library: LibraryFeeds;

	constructor(lister: TitleLister = SDK_TITLE_LISTER, library: LibraryFeeds = SDK_LIBRARY_FEEDS) {
		this.#library = library;
		this.series = new DataBlock({
			fetch: () => lister(MediaKind.SERIES, TITLE_SORTS[this.sort]),
			initial: [],
			isEmpty: (series) => series.length === 0,
			failure: 'Could not load your series.'
		});
		this.coverage = new DataBlock({
			fetch: () =>
				this.#library.coverage(
					this.series.data.map((title) => title.id),
					this.sort === TvSort.MISSING ? CoverageSort.MISSING : undefined
				),
			initial: [],
			isEmpty: () => false,
			failure: 'Could not load episode coverage.'
		});
		this.rows = $derived(this.#rows());
		this.shown = $derived(this.rows.filter((row) => matchesFilter(row, this.filter)));
		this.totalSize = $derived(
			this.coverage.data.reduce((sum, coverage) => sum + coverage.sizeBytes, 0)
		);
	}

	#rows(): SeriesRow[] {
		const byTitle: Record<string, TitleCoverageResponse> = Object.fromEntries(
			this.coverage.data.map((c) => [c.title, c])
		);
		const rows = this.series.data.map((title) => ({ title, coverage: byTitle[title.id] }));
		if (this.sort !== TvSort.MISSING) return rows;
		const order: Record<string, number> = Object.fromEntries(
			this.coverage.data.map((c, index) => [c.title, index])
		);
		const last = this.coverage.data.length;
		return rows.sort((a, b) => (order[a.title.id] ?? last) - (order[b.title.id] ?? last));
	}

	/** How many series a chip holds; Missing episodes is undefined until coverage has answered. */
	count(filter: TvFilter): number | undefined {
		if (!this.#sourceOf(filter).ready) return undefined;
		return this.rows.filter((row) => matchesFilter(row, filter)).length;
	}

	/** The state of the shown results: coverage's loading or error state while they need it. */
	get results(): BlockView {
		const source = this.sort === TvSort.MISSING ? this.coverage : this.#sourceOf(this.filter);
		return filterResults(source, this.shown.length === 0);
	}

	#sourceOf(filter: TvFilter): DataBlockState {
		return filter === TvFilter.MISSING_EPISODES ? this.coverage : this.series;
	}

	select(filter: TvFilter): void {
		this.filter = filter;
	}

	/** Re-sorts on the server: Catalog for its sorts, Library for Missing. */
	async sortBy(sort: TvSort): Promise<void> {
		const before = this.sort;
		this.sort = sort;
		if (TITLE_SORTS[before] !== TITLE_SORTS[sort]) await this.series.refresh();
		if (before === TvSort.MISSING || sort === TvSort.MISSING) await this.coverage.load();
	}

	async load(): Promise<void> {
		await this.series.load();
		await this.coverage.load();
	}

	async refresh(): Promise<void> {
		await this.series.refresh();
		await this.coverage.refresh();
	}

	async #refreshCoverage(title: string): Promise<void> {
		try {
			const [fresh] = await this.#library.coverage([title], undefined);
			if (!fresh) return;
			const data = this.coverage.data.some((c) => c.title === title)
				? this.coverage.data.map((c) => (c.title === title ? fresh : c))
				: [...this.coverage.data, fresh];
			this.coverage.data = this.sort === TvSort.MISSING ? byMissing(data) : data;
		} catch {
			// The row keeps its last coverage until the next update.
		}
	}

	/** Follows catalog and library events until the returned function is called. */
	watch(live: LiveEvents): () => void {
		const stops = CATALOG_EVENTS.map((type) => live.on(type, () => void this.refresh()));
		stops.push(
			...COVERAGE_EVENTS.map((type) =>
				live.on(type, (message) => {
					const title = (message.data as { title?: string }).title;
					if (title && this.series.data.some((series) => series.id === title)) {
						void this.#refreshCoverage(title);
					}
				})
			),
			live.onReset(() => void this.refresh())
		);
		return () => stops.forEach((stop) => stop());
	}
}
