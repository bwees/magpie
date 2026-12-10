import { Stage } from '$lib/activity/pipeline';
import {
	downloadPhaseLabel,
	jobPhaseLabel,
	STEP_NAMES,
	StepName,
	StepState
} from '$lib/activity/steps';
import { StatusStage } from '$lib/components/status';
import { formatEta } from '$lib/downloads/downloads';
import { formatSpeed } from '$lib/format';
import type { PipelineRowResponse, PipelineStepResponse } from '$lib/sdk';

/** The Title page's status model: one status per episode, season and Title, from the pipeline steps. */

export const STEP_LABELS: Record<StepName, string> = {
	[StepName.DOWNLOAD]: 'Download',
	[StepName.IMPORT]: 'Import',
	[StepName.SUBTITLES]: 'Subtitles',
	[StepName.TRANSCODE]: 'Transcode'
};

export const STEP_STATE_LABELS: Record<StepState, string> = {
	[StepState.NONE]: 'Not started',
	[StepState.QUEUED]: 'Queued',
	[StepState.RUNNING]: 'Running',
	[StepState.DONE]: 'Done',
	[StepState.FAILED]: 'Failed',
	[StepState.SKIPPED]: 'Skipped'
};

/** What the status icon of a step in the details shows. */
export const STEP_STATE_STAGES: Record<StepState, StatusStage> = {
	[StepState.NONE]: StatusStage.MISSING,
	[StepState.QUEUED]: StatusStage.MISSING,
	[StepState.RUNNING]: StatusStage.PROCESSING,
	[StepState.DONE]: StatusStage.AVAILABLE,
	[StepState.FAILED]: StatusStage.FAILED,
	[StepState.SKIPPED]: StatusStage.MISSING
};

/** The steps after the import: the episode is watchable while they run. */
const PROCESSING_STEPS = [StepName.SUBTITLES, StepName.TRANSCODE];

const WAITING_LABELS: Record<string, string> = {
	[StepName.SUBTITLES]: 'Waiting for subtitles',
	[StepName.TRANSCODE]: 'Waiting for transcode'
};

const ROW_STAGE_LABELS: Record<string, string> = {
	[Stage.REQUESTED]: 'Waiting',
	[Stage.SEARCHING]: 'Searching',
	[Stage.DOWNLOADING]: 'Downloading',
	[Stage.IMPORTING]: 'Importing',
	[Stage.AVAILABLE]: 'Available'
};

const LABEL_SEPARATOR = ' · ';

/** What Catalog says about an episode that has no pipeline row yet. */
export interface EpisodeFacts {
	released: boolean;
	monitored: boolean;
}

export interface EpisodeStatus {
	stage: StatusStage;
	/** The tooltip and screen reader text, such as "Downloading 42%". */
	label: string;
	/** The file is imported: the episode plays, even while later steps run. */
	watchable: boolean;
	/** Catalog wants the episode: monitored and released. Season and Title states count only these. */
	wanted: boolean;
}

function withPercent(label: string, percent: number | null, separator = ' '): string {
	return percent === null ? label : `${label}${separator}${percent}%`;
}

/** The file is imported, so the movie or episode plays. */
export function isWatchable(row: PipelineRowResponse): boolean {
	return row.stage === Stage.AVAILABLE || row.steps.import.state === StepState.DONE;
}

function failedStep(row: PipelineRowResponse): StepName | undefined {
	return STEP_NAMES.find((name) => row.steps[name].state === StepState.FAILED);
}

function runningProcessLabel(row: PipelineRowResponse, separator = ' '): string | undefined {
	const transcode = row.steps.transcode;
	if (transcode.state === StepState.RUNNING) {
		const phase = transcode.phase ? jobPhaseLabel(transcode.phase) : 'Transcoding';
		return withPercent(phase, transcode.percent, separator);
	}
	if (row.steps.subtitles.state === StepState.RUNNING) return 'Searching subtitles';
	return undefined;
}

function noRowStatus(facts: EpisodeFacts): EpisodeStatus {
	const wanted = facts.released && facts.monitored;
	const label = !facts.released ? 'Not aired' : facts.monitored ? 'Missing' : 'Not monitored';
	return { stage: StatusStage.MISSING, label, watchable: false, wanted };
}

/** One episode's status icon. A failure in any step wins, so exceptions show on the row (LB08). */
export function episodeStatus(
	row: PipelineRowResponse | undefined,
	facts: EpisodeFacts
): EpisodeStatus {
	if (!row) return noRowStatus(facts);
	const wanted = row.wanted;
	const watchable = isWatchable(row);
	const status = (stage: StatusStage, label: string): EpisodeStatus => ({
		stage,
		label,
		watchable,
		wanted
	});
	const failed = failedStep(row);
	if (failed) return status(StatusStage.FAILED, `${STEP_LABELS[failed]} failed`);
	if (row.failed) return status(StatusStage.FAILED, row.detail || 'Failed');
	const { download, import: importStep } = row.steps;
	if (download.state === StepState.RUNNING) {
		return status(StatusStage.DOWNLOADING, withPercent('Downloading', download.percent));
	}
	if (importStep.state === StepState.RUNNING) return status(StatusStage.IMPORTING, 'Importing');
	if (watchable) {
		const running = runningProcessLabel(row);
		if (running) return status(StatusStage.PROCESSING, running);
		const queued = PROCESSING_STEPS.find((name) => row.steps[name].state === StepState.QUEUED);
		if (queued) return status(StatusStage.MISSING, WAITING_LABELS[queued]);
		return status(StatusStage.AVAILABLE, 'Available');
	}
	if (!wanted) return status(StatusStage.MISSING, 'Not monitored');
	if (row.stage === Stage.DOWNLOADING) {
		return status(StatusStage.DOWNLOADING, withPercent('Downloading', row.percent));
	}
	if (row.stage === Stage.IMPORTING) return status(StatusStage.IMPORTING, 'Importing');
	return status(StatusStage.MISSING, ROW_STAGE_LABELS[row.stage] ?? row.stage);
}

/** The season icon takes the most pressing episode state: a failure, then acquisition, then processing. */
const SEASON_PRIORITY = [
	StatusStage.FAILED,
	StatusStage.DOWNLOADING,
	StatusStage.IMPORTING,
	StatusStage.PROCESSING,
	StatusStage.MISSING,
	StatusStage.AVAILABLE
];

export interface SeasonStatus {
	stage: StatusStage;
	/** "4/6 watchable". */
	label: string;
	watchable: number;
	total: number;
}

/** A season's combined icon and watchable count, over the episodes Catalog wants. */
export function seasonStatus(episodes: EpisodeStatus[]): SeasonStatus {
	const wanted = episodes.filter((episode) => episode.wanted);
	const counted = wanted.length > 0 ? wanted : episodes;
	const watchable = counted.filter((episode) => episode.watchable).length;
	const stage =
		SEASON_PRIORITY.find((candidate) => counted.some((episode) => episode.stage === candidate)) ??
		StatusStage.MISSING;
	return {
		stage,
		label: `${watchable}/${counted.length} watchable`,
		watchable,
		total: counted.length
	};
}

export interface TitleStatus {
	stage: StatusStage;
	/** "Downloading · 42%". */
	label: string;
	/** Fills the bar under the label; null shows no bar. */
	percent: number | null;
	/** "18.2 MB/s · 4m left", or the reason for a failure. */
	detail: string;
}

/** The least advanced stage of a row, for a Title with no work and no file. */
const STAGE_ORDER: string[] = [
	Stage.REQUESTED,
	Stage.SEARCHING,
	Stage.DOWNLOADING,
	Stage.IMPORTING,
	Stage.AVAILABLE
];

const WAITING_STAGES: Record<string, StatusStage> = {
	[Stage.REQUESTED]: StatusStage.REQUESTED,
	[Stage.SEARCHING]: StatusStage.SEARCHING
};

function downloadDetail(step: PipelineStepResponse): string {
	const parts: string[] = [];
	if (step.speedBps !== null) parts.push(formatSpeed(step.speedBps));
	if (step.secondsLeft !== null && step.secondsLeft > 0) {
		parts.push(`${formatEta(step.secondsLeft)} left`);
	}
	return parts.join(LABEL_SEPARATOR);
}

/**
 * The status cell of the fact strip. Acquisition comes before subtitles and transcodes. Only wanted
 * rows count, so an unmonitored episode cannot lead the Title (HA12).
 */
export function titleStatus(rows: PipelineRowResponse[]): TitleStatus {
	const wanted = rows.filter((row) => row.wanted);
	const counted = wanted.length > 0 ? wanted : rows;
	const cell = (stage: StatusStage, label: string, percent: number | null = null, detail = '') => ({
		stage,
		label,
		percent,
		detail
	});
	const downloading = counted.find((row) => row.steps.download.state === StepState.RUNNING);
	if (downloading) {
		const step = downloading.steps.download;
		const phase = step.phase ? downloadPhaseLabel(step.phase) : 'Downloading';
		return cell(
			StatusStage.DOWNLOADING,
			withPercent(phase, step.percent, LABEL_SEPARATOR),
			step.percent,
			downloadDetail(step)
		);
	}
	if (counted.some((row) => row.steps.import.state === StepState.RUNNING)) {
		return cell(StatusStage.IMPORTING, 'Importing');
	}
	for (const row of counted) {
		const running = runningProcessLabel(row, LABEL_SEPARATOR);
		if (running) {
			const transcode = row.steps.transcode;
			const percent = transcode.state === StepState.RUNNING ? transcode.percent : null;
			return cell(StatusStage.PROCESSING, running, percent);
		}
	}
	const failures = counted.filter((row) => failedStep(row) || row.failed);
	if (failures.length === 1) {
		const status = episodeStatus(failures[0], { released: true, monitored: true });
		const failed = failedStep(failures[0]);
		const reason = failed ? failures[0].steps[failed].reason : failures[0].detail;
		return cell(StatusStage.FAILED, status.label, null, reason);
	}
	if (failures.length > 1) return cell(StatusStage.FAILED, `${failures.length} failed`);
	if (counted.length === 0) return cell(StatusStage.MISSING, 'Nothing yet');
	if (counted.every(isWatchable)) return cell(StatusStage.AVAILABLE, 'Available');
	const least = counted.reduce((first, row) =>
		STAGE_ORDER.indexOf(row.stage) < STAGE_ORDER.indexOf(first.stage) ? row : first
	);
	return cell(
		WAITING_STAGES[least.stage] ?? StatusStage.MISSING,
		ROW_STAGE_LABELS[least.stage] ?? least.stage,
		null,
		least.detail
	);
}

export interface StepDetail {
	name: StepName;
	label: string;
	state: StepState;
	stateLabel: string;
	stage: StatusStage;
	at: string | null;
	reason: string;
	agentId: string | null;
	release: string;
}

/** The four steps of one movie or episode, in order, for the step details popover. */
export function stepDetails(row: PipelineRowResponse): StepDetail[] {
	return STEP_NAMES.map((name) => {
		const step = row.steps[name];
		const state = step.state as StepState;
		return {
			name,
			label: STEP_LABELS[name],
			state,
			stateLabel: STEP_STATE_LABELS[state] ?? step.state,
			stage: STEP_STATE_STAGES[state] ?? StatusStage.MISSING,
			at: step.at,
			reason: step.reason,
			agentId: step.agentId,
			release: step.release
		};
	});
}

/** The release when every step that names one names the same one; then the details show it once. */
export function sharedRelease(row: PipelineRowResponse): string | undefined {
	const releases = new Set(STEP_NAMES.map((name) => row.steps[name].release).filter(Boolean));
	return releases.size === 1 ? [...releases][0] : undefined;
}
