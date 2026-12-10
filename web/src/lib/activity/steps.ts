import type { PipelineStepsResponse } from '$lib/sdk';
import { JobState } from '$lib/transcode/gpu-jobs';

/** Where one pipeline step of a movie or episode is. Mirrors api.StepState on the server. */
export enum StepState {
	NONE = 'NONE',
	QUEUED = 'QUEUED',
	RUNNING = 'RUNNING',
	DONE = 'DONE',
	FAILED = 'FAILED',
	SKIPPED = 'SKIPPED'
}

/** The four steps, in order. They match the keys of PipelineStepsResponse. */
export enum StepName {
	DOWNLOAD = 'download',
	IMPORT = 'import',
	SUBTITLES = 'subtitles',
	TRANSCODE = 'transcode'
}

export const STEP_NAMES: StepName[] = Object.values(StepName);

/** qBittorrent states that a running download reports. Mirrors acquisition.DownloadState. */
export enum DownloadPhase {
	AWAITING_METADATA = 'AWAITING_METADATA',
	DOWNLOADING = 'DOWNLOADING',
	STALLED = 'STALLED',
	COMPLETED = 'COMPLETED',
	SEEDING = 'SEEDING'
}

const DOWNLOAD_PHASE_LABELS: Record<DownloadPhase, string> = {
	[DownloadPhase.AWAITING_METADATA]: 'Getting metadata',
	[DownloadPhase.DOWNLOADING]: 'Downloading',
	[DownloadPhase.STALLED]: 'Stalled',
	[DownloadPhase.COMPLETED]: 'Completed',
	[DownloadPhase.SEEDING]: 'Seeding'
};

const JOB_PHASE_LABELS: Partial<Record<JobState, string>> = {
	[JobState.QUEUED]: 'Queued',
	[JobState.OFFERED]: 'Waiting for an agent',
	[JobState.LEASED]: 'Starting',
	[JobState.FETCHING]: 'Fetching source',
	[JobState.ENCODING]: 'Encoding',
	[JobState.CHECKING]: 'Checking output',
	[JobState.UPLOADING]: 'Uploading',
	[JobState.VERIFYING]: 'Verifying'
};

const WORD_SEPARATOR = /_/g;

/** Turns an unknown UPPER_SNAKE phase into a sentence-case label. */
function humanize(phase: string): string {
	const words = phase.toLowerCase().replace(WORD_SEPARATOR, ' ');
	return words.charAt(0).toUpperCase() + words.slice(1);
}

export function downloadPhaseLabel(phase: string): string {
	return DOWNLOAD_PHASE_LABELS[phase as DownloadPhase] ?? humanize(phase);
}

export function jobPhaseLabel(phase: string): string {
	return JOB_PHASE_LABELS[phase as JobState] ?? humanize(phase);
}

/** Steps where nothing has run, for rows that have no recorded steps. */
export function stepsNotRun(): PipelineStepsResponse {
	const step = () => ({
		state: StepState.NONE,
		at: null,
		reason: '',
		release: '',
		agentId: null,
		jobId: null,
		phase: '',
		percent: null,
		speedBps: null,
		secondsLeft: null
	});
	return {
		[StepName.DOWNLOAD]: step(),
		[StepName.IMPORT]: step(),
		[StepName.SUBTITLES]: step(),
		[StepName.TRANSCODE]: step()
	};
}
