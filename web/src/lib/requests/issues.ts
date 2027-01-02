import type { ImportResponse, IssueResponse } from '$lib/sdk';
import { NEEDS_YOU_ANCHOR } from '$lib/activity/activity-links';
import { Route } from '$lib/navigation/nav';

// Mirrors server/internal/requests/api: issue kinds, statuses, actions and events.

export enum IssueKind {
	VIDEO = 'VIDEO',
	AUDIO = 'AUDIO',
	SUBTITLE = 'SUBTITLE',
	OTHER = 'OTHER'
}

export const ISSUE_KINDS: IssueKind[] = Object.values(IssueKind);

export const KIND_LABELS: Record<IssueKind, string> = {
	[IssueKind.VIDEO]: 'Video',
	[IssueKind.AUDIO]: 'Audio',
	[IssueKind.SUBTITLE]: 'Subtitle',
	[IssueKind.OTHER]: 'Other'
};

export enum IssueStatus {
	OPEN = 'OPEN',
	ACTION_PENDING = 'ACTION_PENDING',
	RESOLVED = 'RESOLVED'
}

export enum IssueAction {
	REGRAB = 'REGRAB',
	RERUN_SUBTITLES = 'RERUN_SUBTITLES'
}

export const ACTION_LABELS: Record<IssueAction, string> = {
	[IssueAction.REGRAB]: 'Blocklist & re-grab',
	[IssueAction.RERUN_SUBTITLES]: 'Re-run subtitles'
};

/** The fixes that can help each kind of issue. The first is the usual one. */
export const ISSUE_FIXES: Record<string, IssueAction[]> = {
	[IssueKind.VIDEO]: [IssueAction.REGRAB],
	[IssueKind.AUDIO]: [IssueAction.REGRAB],
	[IssueKind.SUBTITLE]: [IssueAction.RERUN_SUBTITLES, IssueAction.REGRAB],
	[IssueKind.OTHER]: [IssueAction.REGRAB, IssueAction.RERUN_SUBTITLES]
};

/** What a pending issue shows while its fix runs. */
export const PENDING_LABELS: Record<IssueAction, string> = {
	[IssueAction.REGRAB]: 'Re-grabbing',
	[IssueAction.RERUN_SUBTITLES]: 'Re-running subtitles'
};

/** IssueResponse.resolvedBy besides a user ID. */
export enum ResolvedBy {
	ACTION = 'ACTION',
	TITLE_REMOVED = 'TITLE_REMOVED'
}

export enum IssueEvent {
	REPORTED = 'requests.IssueReported',
	COMMENTED = 'requests.IssueCommented',
	ACTION_REQUESTED = 'requests.IssueActionRequested',
	RESOLVED = 'requests.IssueResolved'
}

export const ISSUE_EVENTS: IssueEvent[] = Object.values(IssueEvent);

/** Events that change how many issues are open. */
export const OPEN_COUNT_EVENTS: IssueEvent[] = [IssueEvent.REPORTED, IssueEvent.RESOLVED];

/** The chips on the Issues tab. */
export enum IssueFilter {
	OPEN = 'OPEN',
	RESOLVED = 'RESOLVED'
}

export const ISSUE_FILTERS: IssueFilter[] = Object.values(IssueFilter);

export const ISSUE_FILTER_LABELS: Record<IssueFilter, string> = {
	[IssueFilter.OPEN]: 'Open',
	[IssueFilter.RESOLVED]: 'Resolved'
};

export const ISSUE_FILTER_STATUSES: Record<IssueFilter, IssueStatus[]> = {
	[IssueFilter.OPEN]: [IssueStatus.OPEN, IssueStatus.ACTION_PENDING],
	[IssueFilter.RESOLVED]: [IssueStatus.RESOLVED]
};

/** The query parameter that opens an issue's thread on the Requests page; notifications link with it. */
export const ISSUE_QUERY = 'issue';

/** Activity → Needs you, where a waiting download is mapped. */
export const IMPORTS_PATH = `${Route.ACTIVITY}#${NEEDS_YOU_ANCHOR}`;

export function issuePath(id: string): string {
	return `${Route.REQUESTS}?${ISSUE_QUERY}=${id}`;
}

/** Problem codes of the issue routes. Mirrors the Go controller constants. */
export enum IssueProblem {
	IMPORT_WAITING = 'import_waiting'
}

/** The import whose files must be mapped before a REGRAB of the issue can go on. */
export function waitingImportFor(
	issue: Pick<IssueResponse, 'titleId' | 'episode'>,
	imports: ImportResponse[]
): ImportResponse | undefined {
	return imports.find(
		({ title, episodes }) =>
			title === issue.titleId &&
			(!issue.episode ||
				episodes.length === 0 ||
				episodes.some((episode) => episode.id === issue.episode?.id))
	);
}

const EPISODE_NUMBER_WIDTH = 2;

/** "S01E02". */
export function episodeCode(season: number, number: number): string {
	const pad = (n: number) => String(n).padStart(EPISODE_NUMBER_WIDTH, '0');
	return `S${pad(season)}E${pad(number)}`;
}

/** "Severance · S01E02", or just the title for a movie or a whole-series issue. */
export function issueSubject(issue: Pick<IssueResponse, 'titleName' | 'episode'>): string {
	const title = issue.titleName || 'Removed title';
	if (!issue.episode) return title;
	return `${title} · ${episodeCode(issue.episode.season, issue.episode.number)}`;
}

/** Whether a user ID resolved the issue, rather than an action or a removed title. */
export function resolvedByPerson(resolvedBy: string): boolean {
	return resolvedBy !== '' && !Object.values<string>(ResolvedBy).includes(resolvedBy);
}
