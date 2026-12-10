import type { PipelineRowResponse } from '$lib/sdk';
import { formatEta } from '$lib/downloads/downloads';
import { formatSpeed } from '$lib/format';
import { StatusTone } from '$lib/components/status';
import { STAGE_LABELS, Stage } from './pipeline';
import { WorkKind, type LiveWork } from './live-progress-store.svelte';

/** One title on "Live now": all its episodes with work in progress fold into one row. */
export interface LiveTitle {
	titleId: string;
	/** The episodes, or the movie, with work in progress. */
	active: number;
	/** The step that runs now, named by its phase: "Downloading", "Encoding", "Searching". */
	step: string;
	tone: StatusTone;
	/** True while a Download or a transcode Job runs. Only running work has a bar. */
	running: boolean;
	/** 0–100 within the phase; null when the phase has no percent yet. */
	percent: number | null;
	/** Speed and time left, or the row's own detail. */
	detail: string;
	failed: boolean;
	/** The values are the last ones before the live connection dropped. */
	stale: boolean;
}

const WORK_TONES: Record<WorkKind, StatusTone> = {
	[WorkKind.DOWNLOAD]: StatusTone.ACQUIRING,
	[WorkKind.JOB]: StatusTone.PROCESSING
};

/** The status colour of each stage. */
export const STAGE_TONES: Partial<Record<Stage, StatusTone>> = {
	[Stage.REQUESTED]: StatusTone.WAITING,
	[Stage.SEARCHING]: StatusTone.WAITING,
	[Stage.DOWNLOADING]: StatusTone.ACQUIRING,
	[Stage.IMPORTING]: StatusTone.ACQUIRING,
	[Stage.AVAILABLE]: StatusTone.PROCESSING
};

const DETAIL_SEPARATOR = ' · ';

function workDetail(work: LiveWork): string {
	const speed = work.kind === WorkKind.DOWNLOAD && work.speedBps !== null;
	const left = work.secondsLeft ? `${formatEta(work.secondsLeft)} left` : '';
	return [speed ? formatSpeed(work.speedBps ?? undefined) : '', left]
		.filter(Boolean)
		.join(DETAIL_SEPARATOR);
}

function fromWork(titleId: string, rows: PipelineRowResponse[], work: LiveWork): LiveTitle {
	return {
		titleId,
		active: rows.length,
		step: work.phaseLabel || STAGE_LABELS[rows[0].stage as Stage] || rows[0].stage,
		tone: WORK_TONES[work.kind],
		running: true,
		percent: work.percent,
		detail: workDetail(work),
		failed: rows.some((row) => row.failed),
		stale: work.stale
	};
}

function fromRow(titleId: string, rows: PipelineRowResponse[]): LiveTitle {
	const [lead] = rows;
	return {
		titleId,
		active: rows.length,
		step: STAGE_LABELS[lead.stage as Stage] ?? lead.stage,
		tone: lead.failed ? StatusTone.ACTION : (STAGE_TONES[lead.stage as Stage] ?? StatusTone.INFO),
		running: false,
		percent: null,
		detail: lead.detail,
		failed: lead.failed,
		stale: false
	};
}

/**
 * Folds the active rows into one entry per title, in the order the titles first appear. The title's
 * running Download leads, then its running Job; a title with neither shows its row's stage.
 */
export function liveTitles(
	rows: PipelineRowResponse[],
	worksOf: (titleId: string) => LiveWork[]
): LiveTitle[] {
	const byTitle = Map.groupBy(rows, (row) => row.titleId);
	return [...byTitle].map(([titleId, titleRows]) => {
		const [lead] = worksOf(titleId);
		return lead ? fromWork(titleId, titleRows, lead) : fromRow(titleId, titleRows);
	});
}
