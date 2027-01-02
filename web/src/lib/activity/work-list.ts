import type { DownloadResponse, JobResponse, PipelineRowResponse } from '$lib/sdk';
import { StatusTone } from '$lib/components/status';
import { DownloadState } from '$lib/downloads/downloads';
import { formatSize } from '$lib/format';
import {
	detailLabel,
	isWaiting,
	jobName,
	kindLabel,
	stateLabel,
	type JobDetail
} from '$lib/transcode/gpu-jobs';
import { Stage, stageLabel, stageTone } from './pipeline';
import { episodeScope, type EpisodeCode } from './run-log';
import { downloadPhaseLabel, speedAndTimeLeft } from './steps';

/** One download, GPU job or pipeline stage that is in progress for a title. */
export interface WorkLine {
	key: string;
	/** "S02E01–E03". Empty for a movie. */
	scope: string;
	/** What happens now: "Downloading", "Encoding", "Importing". */
	step: string;
	tone: StatusTone;
	/** 0–100. Undefined when the work waits or has no progress. */
	percent?: number;
	/** Speed and time left, or why it waits. */
	detail: string;
	/** The release with its indexer and size, or the kind of GPU job and its agent. */
	facts: string[];
	download?: DownloadResponse;
	job?: JobResponse;
}

/** All the work of one title. */
export interface TitleWork {
	titleId: string;
	name: string;
	lines: WorkLine[];
}

export interface WorkSources {
	downloads: DownloadResponse[];
	jobs: JobResponse[];
	jobDetail: (id: string) => JobDetail | undefined;
	/** The movies and episodes that the pipeline moves now. */
	rows: PipelineRowResponse[];
}

const PERCENT = 100;
const TONE_ORDER = [StatusTone.ACQUIRING, StatusTone.PROCESSING];
/** Downloads and GPU jobs have their own lines. These stages have only a pipeline row. */
const ROW_STAGES: string[] = [Stage.SEARCHING, Stage.IMPORTING];

const percentOf = (progress: number) => Math.floor(progress * PERCENT);

type Owned = { titleId: string; name: string; line: WorkLine };

function downloadLine(
	download: DownloadResponse,
	codeOf: (id: string) => EpisodeCode | undefined
): Owned {
	const moving = download.state === DownloadState.DOWNLOADING;
	return {
		titleId: download.title,
		name: download.titleName,
		line: {
			key: download.id,
			scope: episodeScope(download.episodes, codeOf),
			step: downloadPhaseLabel(download.state),
			tone: moving ? StatusTone.ACQUIRING : StatusTone.WAITING,
			percent: percentOf(download.progress),
			detail: moving ? speedAndTimeLeft(download.speedBps, download.etaSeconds) : '',
			facts: [download.releaseName, download.indexer, formatSize(download.sizeBytes)],
			download
		}
	};
}

function jobLine(job: JobResponse, detail: JobDetail | undefined): Owned {
	const waiting = isWaiting(job);
	return {
		titleId: job.title,
		name: job.titleName || jobName(job),
		line: {
			key: job.id,
			scope: job.episodes,
			step: stateLabel(job),
			tone: waiting ? StatusTone.WAITING : StatusTone.PROCESSING,
			percent: waiting ? undefined : percentOf(job.progress),
			detail: detailLabel(job, detail),
			facts: [kindLabel(job), job.agentName].filter(Boolean),
			job
		}
	};
}

function rowLines(rows: PipelineRowResponse[]): Owned[] {
	const moving = rows.filter((row) => !row.failed && ROW_STAGES.includes(row.stage));
	return [...Map.groupBy(moving, (row) => `${row.titleId}:${row.stage}`)].map(([key, group]) => {
		const [lead] = group;
		const codes = new Map(group.flatMap((row) => (row.episodeId ? [[row.episodeId, row]] : [])));
		return {
			titleId: lead.titleId,
			name: '',
			line: {
				key,
				scope: episodeScope([...codes.keys()], (id) => codes.get(id)),
				step: stageLabel(lead.stage),
				tone: stageTone(lead.stage),
				detail: lead.detail,
				facts: []
			}
		};
	});
}

function order(tone: StatusTone): number {
	const index = TONE_ORDER.indexOf(tone);
	return index === -1 ? TONE_ORDER.length : index;
}

/** The work in progress, one entry per title: what downloads first, then GPU work, then what waits. */
export function workList({ downloads, jobs, jobDetail, rows }: WorkSources): TitleWork[] {
	const codes = new Map(rows.flatMap((row) => (row.episodeId ? [[row.episodeId, row]] : [])));
	const owned = [
		...downloads.map((download) => downloadLine(download, (id) => codes.get(id))),
		...jobs.map((job) => jobLine(job, jobDetail(job.id))),
		...rowLines(rows)
	].sort((a, b) => order(a.line.tone) - order(b.line.tone));
	return [...Map.groupBy(owned, (item) => item.titleId)].map(([titleId, items]) => ({
		titleId,
		name: items.find((item) => item.name)?.name ?? '',
		lines: items.map((item) => item.line)
	}));
}
