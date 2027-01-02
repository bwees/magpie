import type { PipelineRowResponse } from '$lib/sdk';
import { STAGE_STYLES, StatusStage, StatusTone } from '$lib/components/status';

// Mirrors server/internal/activity/api: stage, chip and severity values.

/** The main stages, from least to most advanced. */
export enum Stage {
	REQUESTED = 'REQUESTED',
	SEARCHING = 'SEARCHING',
	DOWNLOADING = 'DOWNLOADING',
	IMPORTING = 'IMPORTING',
	AVAILABLE = 'AVAILABLE'
}

export const STAGE_STATUS: Record<Stage, StatusStage> = {
	[Stage.REQUESTED]: StatusStage.REQUESTED,
	[Stage.SEARCHING]: StatusStage.SEARCHING,
	[Stage.DOWNLOADING]: StatusStage.DOWNLOADING,
	[Stage.IMPORTING]: StatusStage.IMPORTING,
	[Stage.AVAILABLE]: StatusStage.AVAILABLE
};

/** Magpie keeps searching after a search without a release, so that waits. Any other failure needs the user. */
export function failedStage(row: Pick<PipelineRowResponse, 'stage'>): StatusStage {
	return row.stage === Stage.SEARCHING ? StatusStage.SEARCHING : StatusStage.FAILED;
}

export function stageLabel(stage: string): string {
	const status = STAGE_STATUS[stage as Stage];
	return status ? STAGE_STYLES[status].label : stage;
}

export function stageTone(stage: string): StatusTone {
	const status = STAGE_STATUS[stage as Stage];
	return status ? STAGE_STYLES[status].tone : StatusTone.INFO;
}

export enum SubsState {
	PENDING = 'PENDING',
	SETTLED = 'SETTLED'
}

export enum Severity {
	INFO = 'INFO',
	WARN = 'WARN',
	ERROR = 'ERROR'
}
