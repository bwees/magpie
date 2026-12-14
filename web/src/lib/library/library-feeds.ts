import {
	getCoverage,
	listMediaFiles,
	type MediaFileResponse,
	type TitleCoverageResponse
} from '$lib/sdk';
import { chunked } from '$lib/catalog/title-directory.svelte';

/** Mirrors the Go `library.CoverageSort` values. Left out keeps the input order. */
export enum CoverageSort {
	/** The most missing wanted episodes first. */
	MISSING = 'MISSING'
}

/** Library's batch reads behind the Movies and TV pages. The SDK in the app, a fake in tests. */
export interface LibraryFeeds {
	/** The files of each title, grouped by title. */
	files(titles: string[]): Promise<MediaFileResponse[]>;
	/** Wanted episodes, those with a file, those Jellyfin confirmed, and size, per title. */
	coverage(titles: string[], sort?: CoverageSort): Promise<TitleCoverageResponse[]>;
}

async function batched<T>(titles: string[], read: (chunk: string[]) => Promise<T[]>): Promise<T[]> {
	if (titles.length === 0) return [];
	return (await Promise.all(chunked(titles).map(read))).flat();
}

/** Wanted episodes without a file. Files of unwanted episodes never make it negative. */
export function missingOf(coverage: TitleCoverageResponse): number {
	return Math.max(coverage.episodesWanted - coverage.episodesWithFile, 0);
}

async function coverageOf(titles: string[], sort?: CoverageSort): Promise<TitleCoverageResponse[]> {
	const rows = await batched(titles, (chunk) => getCoverage({ titles: chunk, sort }));
	if (sort !== CoverageSort.MISSING) return rows;
	// The server sorts each batch; a stable sort merges the batches in the same order.
	return byMissing(rows);
}

/** Sorts the rows in place, the most missing first. */
export function byMissing(rows: TitleCoverageResponse[]): TitleCoverageResponse[] {
	return rows.sort((a, b) => missingOf(b) - missingOf(a));
}

export const SDK_LIBRARY_FEEDS: LibraryFeeds = {
	files: (titles) => batched(titles, (chunk) => listMediaFiles({ titles: chunk })),
	coverage: coverageOf
};

/** Groups items by the title they belong to. */
export function byTitle<T>(items: T[], titleOf: (item: T) => string): Record<string, T[]> {
	const groups: Record<string, T[]> = {};
	for (const item of items) (groups[titleOf(item)] ??= []).push(item);
	return groups;
}
