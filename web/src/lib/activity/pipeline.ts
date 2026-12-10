// Mirrors server/internal/activity/api: stage, chip and severity values.

export enum Stage {
	REQUESTED = 'REQUESTED',
	SEARCHING = 'SEARCHING',
	DOWNLOADING = 'DOWNLOADING',
	IMPORTING = 'IMPORTING',
	AVAILABLE = 'AVAILABLE'
}

export const STAGE_LABELS: Record<Stage, string> = {
	[Stage.REQUESTED]: 'Requested',
	[Stage.SEARCHING]: 'Searching',
	[Stage.DOWNLOADING]: 'Downloading',
	[Stage.IMPORTING]: 'Importing',
	[Stage.AVAILABLE]: 'Available'
};

export enum SubsState {
	PENDING = 'PENDING',
	SETTLED = 'SETTLED'
}

export enum Severity {
	INFO = 'INFO',
	WARN = 'WARN',
	ERROR = 'ERROR'
}

/** Severities shown with the failure styling: rejections, failures and nothing-accepted searches. */
export const ALERT_SEVERITIES: string[] = [Severity.WARN, Severity.ERROR];

