import { SvelteMap } from 'svelte/reactivity';
import type { DiscoverDetailResponse, MediaKind, RequestResponse } from '$lib/sdk';
import { mediaKey } from './requests';

type MediaLookup = (kind: MediaKind, tmdbId: number) => Promise<DiscoverDetailResponse>;

/** Name, year and poster per requested movie or series. Each one is fetched once. */
export class RequestMedia {
	readonly #byKey = new SvelteMap<string, DiscoverDetailResponse>();
	readonly #lookup: MediaLookup;

	constructor(lookup: MediaLookup) {
		this.#lookup = lookup;
	}

	get(request: RequestResponse): DiscoverDetailResponse | undefined {
		return this.#byKey.get(mediaKey(request.kind, request.tmdbId));
	}

	async load(requests: RequestResponse[]): Promise<void> {
		const missing = Map.groupBy(
			requests.filter((request) => !this.get(request)),
			(request) => mediaKey(request.kind, request.tmdbId)
		);
		await Promise.all(
			[...missing].map(async ([key, [request]]) => {
				try {
					this.#byKey.set(key, await this.#lookup(request.kind, request.tmdbId));
				} catch {
					// The row falls back to the TMDB ID.
				}
			})
		);
	}
}
