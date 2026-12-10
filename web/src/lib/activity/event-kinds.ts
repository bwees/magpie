// Mirrors the event types of the server modules that Activity records.

export enum EventType {
	TITLE_ADDED = 'catalog.TitleAdded',
	RELEASED = 'catalog.WantedReleased',
	SEARCH_STARTED = 'acquisition.SearchStarted',
	SEARCH_COMPLETED = 'acquisition.SearchCompleted',
	GRABBED = 'acquisition.ReleaseGrabbed',
	REJECTED = 'acquisition.ReleaseRejected',
	DOWNLOAD_COMPLETED = 'acquisition.DownloadCompleted',
	DOWNLOAD_FAILED = 'acquisition.DownloadFailed',
	DOWNLOAD_REMOVED = 'acquisition.DownloadRemoved',
	IMPORTED = 'library.FileImported',
	IMPORT_FAILED = 'library.ImportFailed',
	AVAILABLE = 'library.ItemAvailable',
	TRANSCODED = 'library.FileTranscoded',
	SUBTITLE_ADDED = 'subtitles.SubtitleAdded',
	SUBTITLE_MISSING = 'subtitles.SubtitleMissing',
	SUBTITLES_SETTLED = 'subtitles.CoverageSettled',
	JOB_QUEUED = 'transcode.JobQueued',
	JOB_STARTED = 'transcode.JobStarted',
	JOB_FAILED = 'transcode.JobFailed',
	AGENT_ONLINE = 'transcode.AgentOnline',
	AGENT_OFFLINE = 'transcode.AgentOffline',
	SERVICE_HEALTH = 'platform.ServiceHealthChanged',
	REQUEST_CREATED = 'requests.RequestCreated',
	ISSUE_REPORTED = 'requests.IssueReported'
}

/** What a log row is about. It picks the row's icon. */
export enum EventCategory {
	CATALOG = 'CATALOG',
	SEARCH = 'SEARCH',
	DOWNLOAD = 'DOWNLOAD',
	IMPORT = 'IMPORT',
	AVAILABLE = 'AVAILABLE',
	SUBTITLES = 'SUBTITLES',
	TRANSCODE = 'TRANSCODE',
	REQUEST = 'REQUEST',
	ISSUE = 'ISSUE',
	SYSTEM = 'SYSTEM'
}

/** The first rule whose prefix starts the type gives its category. */
const TYPE_CATEGORIES: [string, EventCategory][] = [
	['acquisition.Search', EventCategory.SEARCH],
	['acquisition.', EventCategory.DOWNLOAD],
	[EventType.AVAILABLE, EventCategory.AVAILABLE],
	[EventType.TRANSCODED, EventCategory.TRANSCODE],
	['library.', EventCategory.IMPORT],
	['subtitles.', EventCategory.SUBTITLES],
	['transcode.WhisperCompleted', EventCategory.SUBTITLES],
	['transcode.Agent', EventCategory.SYSTEM],
	['transcode.', EventCategory.TRANSCODE],
	['requests.Issue', EventCategory.ISSUE],
	['requests.', EventCategory.REQUEST],
	['catalog.', EventCategory.CATALOG]
];

export function categoryOf(type: string): EventCategory {
	return TYPE_CATEGORIES.find(([prefix]) => type.startsWith(prefix))?.[1] ?? EventCategory.SYSTEM;
}

/** Steps that tell a reader of the log nothing. The server leaves them out too. */
export const HIDDEN_TYPES: string[] = [EventType.DOWNLOAD_REMOVED];

/** Rows that stand alone: each request and issue is its own story. */
export const STANDALONE_CATEGORIES: EventCategory[] = [EventCategory.REQUEST, EventCategory.ISSUE];

/** The History page filters. Mirrors the server's history categories, with ALL for no filter. */
export enum HistoryCategory {
	ALL = 'ALL',
	NEEDS_YOU = 'NEEDS_YOU',
	GRABS_IMPORTS = 'GRABS_IMPORTS',
	SUBTITLES = 'SUBTITLES',
	TRANSCODES = 'TRANSCODES',
	REQUESTS_ISSUES = 'REQUESTS_ISSUES',
	SYSTEM = 'SYSTEM'
}

export const HISTORY_CATEGORIES: HistoryCategory[] = Object.values(HistoryCategory);

export const HISTORY_CATEGORY_LABELS: Record<HistoryCategory, string> = {
	[HistoryCategory.ALL]: 'All',
	[HistoryCategory.NEEDS_YOU]: 'Needs you',
	[HistoryCategory.GRABS_IMPORTS]: 'Grabs & imports',
	[HistoryCategory.SUBTITLES]: 'Subtitles',
	[HistoryCategory.TRANSCODES]: 'Transcodes',
	[HistoryCategory.REQUESTS_ISSUES]: 'Requests & issues',
	[HistoryCategory.SYSTEM]: 'System'
};
