import { ISSUE_QUERY } from '$lib/requests/issues';
import { Route } from '$lib/navigation/nav';
import { SettingsSection, settingsPath } from '$lib/settings/sections';

// Mirrors server/internal/activity: the notification kinds the bell shows.
export enum NotificationKind {
	REQUEST_PENDING = 'REQUEST_PENDING',
	REQUEST_APPROVED = 'REQUEST_APPROVED',
	REQUEST_DECLINED = 'REQUEST_DECLINED',
	REQUEST_AVAILABLE = 'REQUEST_AVAILABLE',
	ISSUE_REPORTED = 'ISSUE_REPORTED',
	ISSUE_REPLY = 'ISSUE_REPLY',
	ISSUE_RESOLVED = 'ISSUE_RESOLVED',
	IMPORT_FAILED = 'IMPORT_FAILED',
	DOWNLOAD_FAILED = 'DOWNLOAD_FAILED',
	TRANSCODE_FAILED = 'TRANSCODE_FAILED',
	SERVICE_UNREACHABLE = 'SERVICE_UNREACHABLE',
	AGENT_OFFLINE = 'AGENT_OFFLINE',
	GRABBED = 'GRABBED',
	IMPORTED = 'IMPORTED',
	TRANSCODED = 'TRANSCODED',
	BLOCKED_FILE_REJECTED = 'BLOCKED_FILE_REJECTED'
}

const TITLE_PREFIX = '/titles/';
const AGENTS_PATH = `${Route.ACTIVITY}/agents`;
const PATH_BASE = 'http://localhost';

/** The first rule that matches a link names where the row goes. */
const LINK_LABELS: [(url: URL) => boolean, string][] = [
	[(url) => url.pathname === Route.REQUESTS && url.searchParams.has(ISSUE_QUERY), 'Review issue'],
	[(url) => url.pathname === Route.REQUESTS, 'Review request'],
	[(url) => url.pathname === AGENTS_PATH, 'View agent'],
	[(url) => url.pathname.startsWith(TITLE_PREFIX), 'Open title'],
	[(url) => url.pathname === settingsPath(SettingsSection.CONNECTIONS), 'Open connections'],
	[(url) => url.pathname === Route.ACTIVITY, 'Open Activity']
];

/** "Review request", "View agent": names where a bell row goes. "" for a row without a link. */
export function linkLabel(link: string): string {
	if (!link) return '';
	const url = new URL(link, PATH_BASE);
	return LINK_LABELS.find(([matches]) => matches(url))?.[1] ?? '';
}
