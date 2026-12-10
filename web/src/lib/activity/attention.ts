import type { AttentionItemResponse } from '$lib/sdk';

// Mirrors server/internal/activity/api: attention item kinds, actions, tiers and causes.

export enum AttentionKind {
	REQUEST_PENDING = 'REQUEST_PENDING',
	ISSUE_OPEN = 'ISSUE_OPEN',
	PIPELINE_FAILED = 'PIPELINE_FAILED',
	AGENT_OFFLINE = 'AGENT_OFFLINE',
	SERVICE_DOWN = 'SERVICE_DOWN',
	TRANSCODE_FAILED = 'TRANSCODE_FAILED',
	IMPORT_STOPPED = 'IMPORT_STOPPED',
	GPU_JOB_FAILED = 'GPU_JOB_FAILED'
}

export enum AttentionAction {
	APPROVE = 'APPROVE',
	REGRAB = 'REGRAB',
	RERUN_SUBTITLES = 'RERUN_SUBTITLES',
	OPEN_ISSUE = 'OPEN_ISSUE',
	SEARCH_AGAIN = 'SEARCH_AGAIN',
	RETRY = 'RETRY',
	RETRY_IMPORT = 'RETRY_IMPORT',
	MAP_FILES = 'MAP_FILES',
	VIEW_AGENT = 'VIEW_AGENT',
	OPEN_TITLE = 'OPEN_TITLE',
	OPEN_SETTINGS = 'OPEN_SETTINGS'
}

/** NEEDS_YOU items alert. WATCHING items are problems that Magpie still retries on its own. */
export enum AttentionTier {
	NEEDS_YOU = 'NEEDS_YOU',
	WATCHING = 'WATCHING'
}

export enum AttentionCause {
	REQUEST = 'REQUEST',
	ISSUE_VIDEO = 'ISSUE_VIDEO',
	ISSUE_AUDIO = 'ISSUE_AUDIO',
	ISSUE_SUBTITLE = 'ISSUE_SUBTITLE',
	ISSUE_OTHER = 'ISSUE_OTHER',
	NO_ACCEPTED_RELEASE = 'NO_ACCEPTED_RELEASE',
	PIPELINE_FAILED = 'PIPELINE_FAILED',
	IMPORT_FAILED = 'IMPORT_FAILED',
	IMPORT_NEEDS_MAPPING = 'IMPORT_NEEDS_MAPPING',
	TRANSCODE_FAILED = 'TRANSCODE_FAILED',
	GPU_JOB_FAILED = 'GPU_JOB_FAILED',
	AGENT_OFFLINE = 'AGENT_OFFLINE',
	SERVICE_DOWN = 'SERVICE_DOWN'
}

/** The snooze lengths a user can choose. Mirrors the server's SnoozeDay and SnoozeWeek. */
export enum SnoozeLength {
	DAY = 'DAY',
	WEEK = 'WEEK'
}

export const SNOOZE_LABELS: Record<SnoozeLength, string> = {
	[SnoozeLength.DAY]: 'Snooze 1 day',
	[SnoozeLength.WEEK]: 'Snooze 1 week'
};

/** Problems count in the red badge. Pending requests have their own amber count on Requests. */
export function isProblem(item: AttentionItemResponse): boolean {
	return item.kind !== AttentionKind.REQUEST_PENDING;
}

export function needsYou(item: AttentionItemResponse): boolean {
	return item.tier !== AttentionTier.WATCHING;
}
/** What a row is about when it names no title and no subject. */
export const KIND_SUBJECTS: Record<string, string> = {
	[AttentionKind.REQUEST_PENDING]: 'New request',
	[AttentionKind.ISSUE_OPEN]: 'Issue',
	[AttentionKind.PIPELINE_FAILED]: 'Unknown title',
	[AttentionKind.AGENT_OFFLINE]: 'Transcode agent',
	[AttentionKind.SERVICE_DOWN]: 'Connections',
	[AttentionKind.TRANSCODE_FAILED]: 'Unknown title',
	[AttentionKind.IMPORT_STOPPED]: 'Unknown download',
	[AttentionKind.GPU_JOB_FAILED]: 'Unknown title'
};

/** The name of each row's one action. */
export const ACTION_LABELS: Record<AttentionAction, string> = {
	[AttentionAction.APPROVE]: 'Review',
	[AttentionAction.REGRAB]: 'Re-grab',
	[AttentionAction.RERUN_SUBTITLES]: 'Re-run subtitles',
	[AttentionAction.OPEN_ISSUE]: 'Review issue',
	[AttentionAction.SEARCH_AGAIN]: 'Search now',
	[AttentionAction.RETRY]: 'Retry',
	[AttentionAction.RETRY_IMPORT]: 'Retry import',
	[AttentionAction.MAP_FILES]: 'Map files',
	[AttentionAction.VIEW_AGENT]: 'View agent',
	[AttentionAction.OPEN_TITLE]: 'Review',
	[AttentionAction.OPEN_SETTINGS]: 'Open connections'
};
