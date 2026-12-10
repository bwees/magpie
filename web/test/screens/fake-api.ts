import type { Page, Route } from '@playwright/test';
import type { MeResponse, SearchResponse, StartSearchRequest } from '../../src/lib/sdk';
import * as data from './fake-data';
import * as settings from './fake-data-settings';

enum Method {
	GET = 'GET',
	POST = 'POST'
}

interface Endpoint {
	method?: Method;
	path: RegExp;
	/** Extra condition on the query string, for paths that serve several lists. */
	when?: (params: URLSearchParams) => boolean;
	respond: (url: URL, match: RegExpMatchArray, body: unknown) => unknown;
}

const SEARCHES = [data.SEARCH, data.SERIES_SEARCH];

function startedSearch(body: unknown): SearchResponse {
	const { title } = body as StartSearchRequest;
	return SEARCHES.find((search) => search.title === title) ?? data.SEARCH;
}

function searchById(id: string): SearchResponse {
	return SEARCHES.find((search) => search.searchId === id) ?? data.SEARCH;
}

const NOT_FOUND = 404;
const SVG_TYPE = 'image/svg+xml';
const POSTER_PATH = /^\/api\/catalog\/images\/([^/]+)\/poster$/;
const ME_PATH = /^\/api\/identity\/me$/;

function byIds<T>(items: T[], params: URLSearchParams, key: keyof T, param: string): T[] {
	const ids = params.getAll(param).flatMap((value) => value.split(','));
	return items.filter((item) => ids.includes(String(item[key])));
}

// --- W1 Title page: Severance's episode files and the season request picker. ---

const W1_ENDPOINTS: Endpoint[] = [
	{
		path: /^\/api\/library\/files$/,
		when: (params) => params.get('title') === data.SERIES_ID,
		respond: () => data.w1SeriesFiles()
	},
	{ path: /^\/api\/requests\/titles\/[^/]+\/seasons$/, respond: () => data.W1_REQUEST_SEASONS },
	{ method: Method.POST, path: /^\/api\/requests$/, respond: () => data.TITLE_REQUEST }
];

/** A requester with no file permissions, in place of the admin. */
const W1_REQUESTER_ENDPOINTS: Endpoint[] = [
	{ path: /^\/api\/identity\/me$/, respond: () => data.W1_REQUESTER },
	{ path: /^\/api\/access\/titles\/[^/]+$/, respond: () => data.W1_NO_FILE_ACCESS }
];

// --- End of the W1 block. ---

/** Settings and setup screens (stream W4). */
const SETTINGS_ENDPOINTS: Endpoint[] = [
	{ path: /^\/api\/acquisition\/download-options$/, respond: () => settings.DOWNLOAD_OPTIONS },
	{ path: /^\/api\/acquisition\/search-options$/, respond: () => settings.SEARCH_OPTIONS },
	{ path: /^\/api\/platform\/connections$/, respond: () => settings.CONNECTIONS },
	{
		method: Method.POST,
		path: /^\/api\/platform\/connections\/([^/]+)\/probe$/,
		respond: (_url, match) => settings.probe(match[1])
	},
	{ path: /^\/api\/library\/hardlink-check$/, respond: () => settings.HARDLINK_CHECK },
	{ path: /^\/api\/library\/scan$/, respond: () => settings.LIBRARY_SCAN },
	{ path: /^\/api\/catalog\/scan-review$/, respond: () => [] },
	{ path: /^\/api\/library\/storage\/thresholds$/, respond: () => settings.STORAGE_THRESHOLDS },
	{ path: /^\/api\/activity\/notification-kinds$/, respond: () => settings.NOTIFICATION_KINDS },
	{ path: /^\/api\/activity\/notification-urls$/, respond: () => settings.NOTIFICATION_URLS },
	{ path: /^\/api\/identity\/setup\/progress$/, respond: () => settings.SETUP_PROGRESS }
];

// ---- W5 Home and Activity: Live now, request stages, the GPU board and the queue that pages on the
// server. The requester sees two more requests of their own. ----

const W5_QUEUED = 'QUEUED';

const W5_REQUESTER_ENDPOINTS: Endpoint[] = [
	{ path: /^\/api\/requests$/, respond: (url) => data.w5RequesterRequests(url.searchParams) },
	{
		path: /^\/api\/catalog\/discover\/[^/]+\/(\d+)$/,
		respond: (_, match) => data.w5DiscoverDetail(Number(match[1]))
	}
];

const W5_ENDPOINTS: Endpoint[] = [
	{
		path: /^\/api\/activity\/pipeline$/,
		when: (params) => params.has('active'),
		respond: () => data.W5_ACTIVE_PIPELINE
	},
	{
		path: /^\/api\/activity\/pipeline$/,
		when: (params) => params.has('requests'),
		respond: (url) => data.w5RequestStages(url.searchParams)
	},
	{
		path: /^\/api\/transcode\/jobs$/,
		when: (params) => params.getAll('state').join(',').split(',').includes(W5_QUEUED),
		respond: (url) => data.w5QueuePage(url.searchParams)
	},
	{ path: /^\/api\/transcode\/jobs$/, respond: () => data.W5_JOBS },
	{ path: /^\/api\/activity\/notification-kinds$/, respond: () => data.W5_NOTIFICATION_KINDS },
	{ path: /^\/api\/activity\/notification-urls$/, respond: () => data.W5_NOTIFICATION_URLS }
];

// ---- end W5 ----

const ENDPOINTS: Endpoint[] = [
	...W1_ENDPOINTS,
	...W5_ENDPOINTS,
	{ path: /^\/api\/access\/titles\/[^/]+$/, respond: () => data.TITLE_ACCESS },
	{ path: /^\/api\/activity\/attention$/, respond: () => data.ATTENTION },
	// W2 shell and events.
	{ path: /^\/api\/activity\/attention\/resolved$/, respond: () => data.RESOLVED_ATTENTION },
	{
		method: Method.POST,
		path: /^\/api\/activity\/attention\/[^/]+\/(snooze|mute|dismiss|restore)$/,
		respond: () => ({})
	},
	{
		path: /^\/api\/activity\/notifications$/,
		respond: (url) => data.bellPage(url.searchParams)
	},
	{
		path: /^\/api\/activity\/pipeline$/,
		when: (params) => params.has('active'),
		respond: () => data.ACTIVE_PIPELINE
	},
	{
		path: /^\/api\/activity\/pipeline$/,
		when: (params) => params.has('recent'),
		respond: () => data.PIPELINE.filter((row) => row.episodeId === null)
	},
	{
		path: /^\/api\/activity\/pipeline$/,
		when: (params) => params.has('title'),
		respond: (url) => data.PIPELINE.filter((row) => row.titleId === url.searchParams.get('title'))
	},
	{
		path: /^\/api\/activity\/pipeline$/,
		respond: (url) => byIds(data.PIPELINE, url.searchParams, 'titleId', 'titles')
	},
	{ path: /^\/api\/activity\/timeline$/, respond: () => data.TIMELINE },
	{ path: /^\/api\/activity\/history$/, respond: () => data.HISTORY },
	{
		path: /^\/api\/catalog\/titles\/([^/]+)$/,
		respond: (_, match) => data.TITLES.find((title) => title.id === match[1])
	},
	{
		path: /^\/api\/catalog\/titles$/,
		when: (params) => params.has('ids'),
		respond: (url) => byIds(data.TITLES, url.searchParams, 'id', 'ids')
	},
	{
		path: /^\/api\/catalog\/titles$/,
		respond: (url) => data.TITLES.filter((title) => title.kind === url.searchParams.get('kind'))
	},
	{
		path: /^\/api\/catalog\/discover\/[^/]+\/(\d+)$/,
		respond: (_, match) => data.discoverDetail(Number(match[1]))
	},
	{
		path: /^\/api\/library\/coverage$/,
		respond: (url) => byIds(data.COVERAGE, url.searchParams, 'title', 'titles')
	},
	{
		path: /^\/api\/library\/files$/,
		respond: (url) => {
			const params = url.searchParams;
			const wanted = params.has('title') ? [params.get('title') ?? ''] : params.getAll('titles');
			const ids = wanted.flatMap((value) => value.split(','));
			return data.FILED_MOVIES.filter((id) => ids.includes(id)).map(data.mediaFile);
		}
	},
	{ path: /^\/api\/library\/imports$/, respond: () => [] },
	{ path: /^\/api\/requests\/issues$/, respond: (url) => data.issueList(url.searchParams) },
	{
		path: /^\/api\/requests\/issues\/([^/]+)$/,
		respond: (_, match) => data.issueThread(match[1])
	},
	{ path: /^\/api\/requests$/, respond: (url) => data.requestList(url.searchParams) },
	{ path: /^\/api\/requests\/([^/]+)$/, respond: (_, match) => data.requestById(match[1]) },
	{ path: /^\/api\/catalog\/discover$/, respond: () => data.TRENDING },
	{ path: /^\/api\/catalog\/languages$/, respond: () => data.WANTED_LANGUAGES },
	{ path: /^\/api\/catalog\/titles\/[^/]+\/episode-groups$/, respond: () => data.EPISODE_GROUPS },
	{
		path: /^\/api\/subtitles\/files\/([^/]+)$/,
		respond: (_, match) => data.fileSubtitles(match[1])
	},
	{ path: /^\/api\/acquisition\/profiles$/, respond: () => data.PROFILES },
	{ path: /^\/api\/acquisition\/downloads$/, respond: () => data.DOWNLOADS },
	{ path: /^\/api\/acquisition\/blocklist$/, respond: () => [] },
	{
		path: /^\/api\/acquisition\/cutoff$/,
		respond: (url) => data.cutoffStatus(url.searchParams.get('title') ?? '')
	},
	{ path: /^\/api\/acquisition\/indexers$/, respond: () => data.INDEXERS },
	{ path: /^\/api\/acquisition\/indexer-options$/, respond: () => data.INDEXER_OPTIONS },
	{
		method: Method.POST,
		path: /^\/api\/acquisition\/searches$/,
		respond: (_url, _match, body) => startedSearch(body)
	},
	{
		path: /^\/api\/acquisition\/searches\/([^/]+)$/,
		respond: (_url, match) => searchById(match[1])
	},
	{ path: /^\/api\/transcode\/agents$/, respond: () => data.AGENTS },
	{ path: /^\/api\/transcode\/jobs$/, respond: () => data.JOBS },
	{ path: /^\/api\/transcode\/settings$/, respond: () => data.TRANSCODE_SETTINGS },
	{ path: /^\/api\/transcode\/backlog$/, respond: () => data.TRANSCODE_BACKLOG },
	{ path: /^\/api\/transcode\/exclusions$/, respond: () => [] },
	// ---- W3 library, requests and storage ----
	{ path: /^\/api\/library\/storage$/, respond: () => data.STORAGE },
	// ---- end W3 ----
	...SETTINGS_ENDPOINTS
];

function posterSvg(id: string): string {
	const colour = data.POSTER_COLOURS[id] ?? '#444444';
	return `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="300"><rect width="200" height="300" fill="${colour}"/></svg>`;
}

/**
 * Serves every /api request from fake-data and keeps the live socket open but silent.
 * Requests it has no answer for are recorded, so a test can fail when a screen calls something new.
 */
export class FakeApi {
	readonly unhandled: string[] = [];
	/** Endpoints that answer before the shared ones, such as another signed-in user. */
	#overrides: Endpoint[] = [];
	/** Who /api/identity/me says is signed in, when no override answers it. */
	me: MeResponse = data.ME;

	/** Answers as a requester when requester is true, and as the admin when it is false. */
	signIn(requester: boolean): void {
		this.me = data.ME;
		this.#overrides = requester ? [...W5_REQUESTER_ENDPOINTS, ...W1_REQUESTER_ENDPOINTS] : [];
	}

	async install(page: Page): Promise<void> {
		await page.routeWebSocket(/\/api\/live$/, () => {});
		await page.route(/\/api\//, (route) => this.#answer(route));
	}

	async #answer(route: Route): Promise<void> {
		const request = route.request();
		const url = new URL(request.url());
		const poster = url.pathname.match(POSTER_PATH);
		if (poster) {
			return route.fulfill({ contentType: SVG_TYPE, body: posterSvg(poster[1]) });
		}
		const me: Endpoint = { path: ME_PATH, respond: () => this.me };
		for (const endpoint of [...this.#overrides, me, ...ENDPOINTS]) {
			const match = url.pathname.match(endpoint.path);
			if (
				match &&
				(endpoint.method ?? Method.GET) === request.method() &&
				(endpoint.when?.(url.searchParams) ?? true)
			) {
				return route.fulfill({ json: endpoint.respond(url, match, request.postDataJSON()) });
			}
		}
		this.unhandled.push(`${request.method()} ${url.pathname}${url.search}`);
		return route.fulfill({ status: NOT_FOUND, json: { title: 'Not in the fake API' } });
	}
}
