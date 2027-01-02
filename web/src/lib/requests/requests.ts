import {
	apiErrorStatus,
	apiProblemCode,
	type RequestResponse,
	type StatusCountResponse
} from '$lib/sdk';
import { LibraryEvent } from '$lib/library/library';
import { StatusTone } from '$lib/components/status';

// Mirrors server/internal/requests/api: status and scope values, and the request events.

export enum RequestStatus {
	PENDING = 'PENDING',
	APPROVED = 'APPROVED',
	PROCESSING = 'PROCESSING',
	PARTIALLY_AVAILABLE = 'PARTIALLY_AVAILABLE',
	AVAILABLE = 'AVAILABLE',
	DECLINED = 'DECLINED',
	FAILED = 'FAILED'
}

export enum RequestScope {
	MOVIE = 'MOVIE',
	ALL_SEASONS = 'ALL_SEASONS',
	SEASONS = 'SEASONS'
}

export enum RequestEvent {
	CREATED = 'requests.RequestCreated',
	APPROVED = 'requests.RequestApproved',
	DECLINED = 'requests.RequestDeclined',
	CANCELLED = 'requests.RequestCancelled',
	LINKED = 'requests.RequestLinked',
	AVAILABLE = 'requests.RequestAvailable'
}

export const REQUEST_EVENTS: RequestEvent[] = Object.values(RequestEvent);

/** Library's event for a movie or episodes Jellyfin confirmed; it moves request progress. */
export const ITEM_AVAILABLE_EVENT = LibraryEvent.ITEM_AVAILABLE;

/**
 * How long after ItemAvailable the Requests page refetches. The browser gets the event as Library
 * commits it, before Requests has counted it, and Requests publishes nothing for partial progress.
 */
export const ITEM_AVAILABLE_SETTLE_MS = 1500;

/** Events that change how many requests are pending. */
export const PENDING_EVENTS: RequestEvent[] = [
	RequestEvent.CREATED,
	RequestEvent.APPROVED,
	RequestEvent.DECLINED,
	RequestEvent.CANCELLED
];

/** Problem codes of POST /api/requests conflicts. Mirrors the Go controller constants. */
export enum RequestProblem {
	ALREADY_REQUESTED = 'already_requested',
	ALREADY_MONITORED = 'already_monitored'
}

/** The tabs of the Requests page. */
export enum RequestsTab {
	REQUESTS = 'requests',
	ISSUES = 'issues'
}

/** The query parameter that picks the Requests page's tab. */
export const REQUESTS_TAB_QUERY = 'tab';

/** The query parameters that keep each tab's filter, so Back returns to them. */
export enum FilterParam {
	REQUESTS = 'filter',
	ISSUES = 'issues'
}

/** The status chips on the Requests page. */
export enum StatusFilter {
	PENDING = 'PENDING',
	APPROVED = 'APPROVED',
	FAILED = 'FAILED',
	AVAILABLE = 'AVAILABLE',
	DECLINED = 'DECLINED',
	ALL = 'ALL'
}

export const STATUS_FILTERS: StatusFilter[] = Object.values(StatusFilter);

/** One status colour per request status: in progress is acquisition, declined is information. */
export const REQUEST_STATUS_TONES: Record<RequestStatus, StatusTone> = {
	[RequestStatus.PENDING]: StatusTone.WAITING,
	[RequestStatus.APPROVED]: StatusTone.ACQUIRING,
	[RequestStatus.PROCESSING]: StatusTone.ACQUIRING,
	[RequestStatus.PARTIALLY_AVAILABLE]: StatusTone.ACQUIRING,
	[RequestStatus.AVAILABLE]: StatusTone.DONE,
	[RequestStatus.DECLINED]: StatusTone.INFO,
	[RequestStatus.FAILED]: StatusTone.ACTION
};

export const EMPTY_TEXT: Record<StatusFilter, string> = {
	[StatusFilter.PENDING]: 'No pending requests. New requests show here.',
	[StatusFilter.APPROVED]: 'No approved requests are in progress.',
	[StatusFilter.FAILED]: 'No failed requests.',
	[StatusFilter.AVAILABLE]: 'No requests are available yet.',
	[StatusFilter.DECLINED]: 'No declined requests.',
	[StatusFilter.ALL]: 'No requests yet.'
};

export const FILTER_LABELS: Record<StatusFilter, string> = {
	[StatusFilter.PENDING]: 'Pending',
	[StatusFilter.APPROVED]: 'Approved',
	[StatusFilter.FAILED]: 'Failed',
	[StatusFilter.AVAILABLE]: 'Available',
	[StatusFilter.DECLINED]: 'Declined',
	[StatusFilter.ALL]: 'All'
};

/** The statuses each chip lists. Approved covers everything on its way. */
export const FILTER_STATUSES: Record<StatusFilter, RequestStatus[]> = {
	[StatusFilter.PENDING]: [RequestStatus.PENDING],
	[StatusFilter.APPROVED]: [
		RequestStatus.APPROVED,
		RequestStatus.PROCESSING,
		RequestStatus.PARTIALLY_AVAILABLE
	],
	[StatusFilter.FAILED]: [RequestStatus.FAILED],
	[StatusFilter.AVAILABLE]: [RequestStatus.AVAILABLE],
	[StatusFilter.DECLINED]: [RequestStatus.DECLINED],
	[StatusFilter.ALL]: []
};

export const STATUS_LABELS: Record<RequestStatus, string> = {
	[RequestStatus.PENDING]: 'Pending',
	[RequestStatus.APPROVED]: 'Approved',
	[RequestStatus.PROCESSING]: 'Processing',
	[RequestStatus.PARTIALLY_AVAILABLE]: 'Partly available',
	[RequestStatus.AVAILABLE]: 'Available',
	[RequestStatus.DECLINED]: 'Declined',
	[RequestStatus.FAILED]: 'Failed'
};

/** Requests that still cover their scope, so the search shows them as Requested. */
export const OPEN_STATUSES: RequestStatus[] = [
	RequestStatus.PENDING,
	RequestStatus.APPROVED,
	RequestStatus.PROCESSING,
	RequestStatus.PARTIALLY_AVAILABLE,
	RequestStatus.AVAILABLE
];

/** The approved statuses: the request's Title is in the library or on its way. */
export const TRACKING_STATUSES: RequestStatus[] = [
	RequestStatus.APPROVED,
	RequestStatus.PROCESSING,
	RequestStatus.PARTIALLY_AVAILABLE,
	RequestStatus.AVAILABLE
];

/** How many requests a chip holds. ALL counts every status. */
export function filterCount(counts: StatusCountResponse[], filter: StatusFilter): number {
	const statuses = FILTER_STATUSES[filter];
	return counts
		.filter((c) => statuses.length === 0 || statuses.includes(c.status as RequestStatus))
		.reduce((sum, c) => sum + c.count, 0);
}

/** The status badge: a partly available request shows its progress, e.g. "4 of 10 available". */
export function statusLabel(
	request: Pick<RequestResponse, 'status' | 'availableItems' | 'totalItems'>
): string {
	if (request.status === RequestStatus.PARTIALLY_AVAILABLE) {
		return `${request.availableItems} of ${request.totalItems} available`;
	}
	return STATUS_LABELS[request.status as RequestStatus];
}

const SEASON_SEPARATOR = ', ';

/** "Movie", "All seasons", "Season 2" or "Seasons 1, 3". */
export function scopeLabel(scope: string, seasons: number[]): string {
	switch (scope) {
		case RequestScope.MOVIE:
			return 'Movie';
		case RequestScope.ALL_SEASONS:
			return 'All seasons';
		default:
			return seasons.length === 1
				? `Season ${seasons[0]}`
				: `Seasons ${seasons.join(SEASON_SEPARATOR)}`;
	}
}

/** Identifies a movie or series across TMDB results and requests. */
export function mediaKey(kind: string, tmdbId: number): string {
	return `${kind}:${tmdbId}`;
}

const HTTP_CONFLICT = 409;

/** The problem code of a 409 from POST /api/requests, or undefined for any other error. */
export function conflictOf(error: unknown): RequestProblem | undefined {
	if (apiErrorStatus(error) !== HTTP_CONFLICT) return undefined;
	const code = apiProblemCode(error);
	return Object.values<string>(RequestProblem).includes(code ?? '')
		? (code as RequestProblem)
		: undefined;
}

const INITIALS_LIMIT = 2;

/** Up to two initials for a requester's avatar. */
export function initials(name: string): string {
	return name
		.split(/\s+/)
		.filter(Boolean)
		.slice(0, INITIALS_LIMIT)
		.map((part) => part[0].toUpperCase())
		.join('');
}
