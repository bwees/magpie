import { Route } from '$lib/navigation/nav';
import { MediaKind } from './title-page.svelte';

export enum LibraryKind {
	ALL = 'ALL',
	MOVIE = MediaKind.MOVIE,
	SERIES = MediaKind.SERIES
}

export const KIND_LABELS: Record<LibraryKind, string> = {
	[LibraryKind.ALL]: 'All',
	[LibraryKind.MOVIE]: 'Movies',
	[LibraryKind.SERIES]: 'TV'
};

export enum LibrarySort {
	NAME = 'NAME',
	ADDED = 'ADDED',
	NEXT = 'NEXT',
	SIZE = 'SIZE'
}

export const SORT_LABELS: Record<LibrarySort, string> = {
	[LibrarySort.NAME]: 'Name',
	[LibrarySort.ADDED]: 'Recently added',
	[LibrarySort.NEXT]: 'Coming up',
	[LibrarySort.SIZE]: 'Largest'
};

/** The query parameters of /library, so Back and a shared link keep the view. */
enum LibraryParam {
	KIND = 'kind',
	SORT = 'sort',
	FIND = 'q',
	MISSING = 'missing'
}

export interface LibraryQuery {
	kind: LibraryKind;
	sort: LibrarySort;
	find: string;
	missingOnly: boolean;
}

function oneOf<T extends string>(values: T[], value: string | null, fallback: T): T {
	return values.find((known) => known === value) ?? fallback;
}

export function libraryQueryFrom(params: URLSearchParams): LibraryQuery {
	return {
		kind: oneOf(Object.values(LibraryKind), params.get(LibraryParam.KIND), LibraryKind.ALL),
		sort: oneOf(Object.values(LibrarySort), params.get(LibraryParam.SORT), LibrarySort.NAME),
		find: params.get(LibraryParam.FIND) ?? '',
		missingOnly: params.has(LibraryParam.MISSING)
	};
}

/** The link of a view, with only what differs from the whole library by name. */
export function libraryPath(query: Partial<LibraryQuery>): string {
	const params = new URLSearchParams();
	if (query.kind && query.kind !== LibraryKind.ALL) params.set(LibraryParam.KIND, query.kind);
	if (query.sort && query.sort !== LibrarySort.NAME) params.set(LibraryParam.SORT, query.sort);
	if (query.find) params.set(LibraryParam.FIND, query.find);
	if (query.missingOnly) params.set(LibraryParam.MISSING, '');
	return params.size > 0 ? `${Route.LIBRARY}?${params}` : Route.LIBRARY;
}
