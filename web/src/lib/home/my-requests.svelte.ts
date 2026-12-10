import { SvelteMap } from 'svelte/reactivity';
import type {
	DiscoverDetailResponse,
	PipelineRowResponse,
	ProjectionUpdated,
	RequestResponse
} from '$lib/sdk';
import { DataBlock } from '$lib/data-block.svelte';
import { LiveEventType, Projection, type LiveEvents } from '$lib/activity/activity-source';
import { SDK_FEEDS, type ActivityFeeds } from '$lib/activity/feeds';
import { STAGE_LABELS, Stage } from '$lib/activity/pipeline';
import { STAGE_TONES } from '$lib/activity/live-now';
import { StatusTone } from '$lib/components/status';
import { SDK_REQUESTS_API, type RequestsApi } from '$lib/requests/requests-api';
import {
	ITEM_AVAILABLE_EVENT,
	ITEM_AVAILABLE_SETTLE_MS,
	REQUEST_EVENTS,
	REQUEST_STATUS_TONES,
	RequestStatus,
	mediaKey,
	statusLabel
} from '$lib/requests/requests';

/** Statuses whose request is on its way, so the pipeline stage says more than the status. */
const IN_FLIGHT: string[] = [RequestStatus.APPROVED, RequestStatus.PROCESSING];

/** The reason the server gives for each closed-out status. */
const REASONS: Partial<Record<RequestStatus, (request: RequestResponse) => string>> = {
	[RequestStatus.DECLINED]: (request) => request.declineReason,
	[RequestStatus.FAILED]: (request) => request.failureReason
};

/** Home shows the newest requests; the rest are on the Requests page. */
export const RECENT_REQUESTS = 3;

export interface RequestBadge {
	label: string;
	failed: boolean;
	/** The pipeline's live detail, e.g. "Waiting for Jellyfin", or why the request was declined. */
	detail: string;
}

/** A requester's Home: their own requests, each with its live pipeline stage. */
export class MyRequests {
	readonly block: DataBlock<RequestResponse[]>;
	/** Name, year and poster per movie or series, keyed by mediaKey. */
	readonly media = new SvelteMap<string, DiscoverDetailResponse>();
	/** Each request's summary row, from its own seasons, keyed by request ID. */
	readonly stages = new SvelteMap<string, PipelineRowResponse>();

	readonly #userId: string;
	readonly #requests: RequestsApi;
	readonly #feeds: ActivityFeeds;

	constructor(
		userId: string,
		requests: RequestsApi = SDK_REQUESTS_API,
		feeds: ActivityFeeds = SDK_FEEDS
	) {
		this.#userId = userId;
		this.#requests = requests;
		this.#feeds = feeds;
		this.block = new DataBlock({
			fetch: () => this.#fetch(),
			initial: [],
			isEmpty: (items) => items.length === 0,
			failure: 'Could not load your requests.'
		});
	}

	get items(): RequestResponse[] {
		return this.block.data;
	}

	load(): Promise<void> {
		return this.block.load();
	}

	async #fetch(): Promise<RequestResponse[]> {
		const all = await this.#requests.list([]);
		const mine = all.items.filter((request) => request.requester.id === this.#userId);
		await Promise.all([this.#loadMedia(mine), this.#loadStages(this.#linked(mine))]);
		return mine;
	}

	/** The newest requests, for Home. */
	get recent(): RequestResponse[] {
		return this.items.slice(0, RECENT_REQUESTS);
	}

	/** The requests Catalog has linked to a title: only those have pipeline rows. */
	#linked(requests: RequestResponse[]): string[] {
		return requests.flatMap((request) => (request.titleId ? [request.id] : []));
	}

	async #loadMedia(requests: RequestResponse[]): Promise<void> {
		const missing = requests.filter((r) => !this.media.has(mediaKey(r.kind, r.tmdbId)));
		await Promise.all(
			missing.map(async (request) => {
				try {
					this.media.set(
						mediaKey(request.kind, request.tmdbId),
						await this.#requests.media(request.kind, request.tmdbId)
					);
				} catch {
					// The row falls back to the TMDB ID.
				}
			})
		);
	}

	async #loadStages(requests: string[]): Promise<void> {
		if (requests.length === 0) return;
		try {
			for (const row of await this.#feeds.requestStages(requests)) {
				if (row.requestId) this.stages.set(row.requestId, row);
			}
		} catch {
			// Rows show their request status until the next update.
		}
	}

	mediaOf(request: RequestResponse): DiscoverDetailResponse | undefined {
		return this.media.get(mediaKey(request.kind, request.tmdbId));
	}

	nameOf(request: RequestResponse): string {
		return this.mediaOf(request)?.name ?? `TMDB ${request.tmdbId}`;
	}

	/** The stage of the requested seasons while the request is on its way; the status otherwise. */
	badge(request: RequestResponse): RequestBadge {
		const row = this.stages.get(request.id);
		if (row && IN_FLIGHT.includes(request.status)) {
			return {
				label: STAGE_LABELS[row.stage as Stage] ?? row.stage,
				failed: row.failed,
				detail: row.detail
			};
		}
		const reason = REASONS[request.status as RequestStatus];
		return {
			label: statusLabel(request),
			failed: reason !== undefined,
			detail: reason?.(request) ?? ''
		};
	}

	/** The badge colour: the stage's while the request is on its way, the status's otherwise. */
	tone(request: RequestResponse): StatusTone {
		const row = this.stages.get(request.id);
		if (row && IN_FLIGHT.includes(request.status)) {
			if (row.failed) return StatusTone.ACTION;
			return STAGE_TONES[row.stage as Stage] ?? StatusTone.INFO;
		}
		return REQUEST_STATUS_TONES[request.status as RequestStatus] ?? StatusTone.INFO;
	}

	/** Follows request and pipeline events until the returned function is called. */
	watch(live: LiveEvents): () => void {
		let settle: ReturnType<typeof setTimeout> | undefined;
		const stops = REQUEST_EVENTS.map((type) => live.on(type, () => void this.block.refresh()));
		stops.push(
			live.on(ITEM_AVAILABLE_EVENT, () => {
				clearTimeout(settle);
				settle = setTimeout(() => void this.block.refresh(), ITEM_AVAILABLE_SETTLE_MS);
			}),
			() => clearTimeout(settle),
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				const update = message.data as ProjectionUpdated;
				if (update.projection !== Projection.PIPELINE || !update.title) return;
				const changed = this.items.filter((request) => request.titleId === update.title);
				void this.#loadStages(changed.map((request) => request.id));
			}),
			live.onReset(() => void this.block.refresh())
		);
		return () => stops.forEach((stop) => stop());
	}
}
