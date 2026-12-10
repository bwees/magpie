import type { PipelineRowResponse, TitleCoverageResponse } from '$lib/sdk';
import { STAGE_LABELS, Stage } from '$lib/activity/pipeline';
import { StepName, StepState } from '$lib/activity/steps';
import { STAGE_STYLES, StatusStage } from '$lib/components/status';
import { missingOf } from '$lib/library/library-feeds';

/** What the status icon on a library poster shows. */
export interface PosterStatus {
	stage: StatusStage;
	/** The tooltip and screen reader text. */
	label: string;
	/** Download progress, 0–100, for the bar on the poster. */
	percent?: number;
}

const STATUS_STAGES: Record<Stage, StatusStage> = {
	[Stage.REQUESTED]: StatusStage.REQUESTED,
	[Stage.SEARCHING]: StatusStage.SEARCHING,
	[Stage.DOWNLOADING]: StatusStage.DOWNLOADING,
	[Stage.IMPORTING]: StatusStage.IMPORTING,
	[Stage.AVAILABLE]: StatusStage.AVAILABLE
};

/** Steps that run after the import, while the title is already watchable. */
const PROCESSING_STEPS = [StepName.SUBTITLES, StepName.TRANSCODE];

function style(stage: StatusStage): PosterStatus {
	return { stage, label: STAGE_STYLES[stage].label };
}

/** A movie's status from its summary row, or from its files when it has no row. */
export function movieStatus(row: PipelineRowResponse | undefined, hasFile: boolean): PosterStatus {
	if (!row) return style(hasFile ? StatusStage.AVAILABLE : StatusStage.MISSING);
	if (row.failed) {
		const failed = STAGE_STYLES[StatusStage.FAILED].label;
		return { stage: StatusStage.FAILED, label: row.detail ? `${failed}: ${row.detail}` : failed };
	}
	const stage = row.stage as Stage;
	if (
		stage === Stage.AVAILABLE &&
		PROCESSING_STEPS.some((name) => row.steps[name].state === StepState.RUNNING)
	) {
		return style(StatusStage.PROCESSING);
	}
	const label = STAGE_LABELS[stage] ?? row.stage;
	const status = STATUS_STAGES[stage] ?? StatusStage.REQUESTED;
	const percent = row.steps.download.percent;
	if (stage === Stage.DOWNLOADING && percent !== null) {
		return { stage: status, label: `${label} ${percent}%`, percent };
	}
	return { stage: status, label };
}

const COMPLETE_LABEL = 'Complete';

/** A series' status from its coverage: complete, or how many wanted episodes are missing. */
export function seriesStatus(
	coverage: TitleCoverageResponse | undefined
): PosterStatus | undefined {
	if (!coverage) return undefined;
	const missing = missingOf(coverage);
	if (missing === 0) return { stage: StatusStage.AVAILABLE, label: COMPLETE_LABEL };
	return {
		stage: StatusStage.INCOMPLETE,
		label: `${missing} episode${missing === 1 ? '' : 's'} missing`
	};
}
