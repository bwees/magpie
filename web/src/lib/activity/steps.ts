import type { PipelineStepsResponse } from '$lib/sdk';
import { formatEta } from '$lib/downloads/downloads';
import { formatSpeed } from '$lib/format';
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

/** The steps after the import: the movie or episode plays while they run. */
export const PROCESSING_STEPS = [StepName.SUBTITLES, StepName.TRANSCODE];

const DETAIL_SEPARATOR = ' · ';

/** "18.2 MB/s · 4m left", with each part left out when it is unknown. */
export function speedAndTimeLeft(speedBps: number | null, secondsLeft: number | null): string {
	const speed = speedBps === null ? '' : formatSpeed(speedBps);
	const left = secondsLeft !== null && secondsLeft > 0 ? `${formatEta(secondsLeft)} left` : '';
	return [speed, left].filter(Boolean).join(DETAIL_SEPARATOR);
}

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
