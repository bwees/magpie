import { SubsState } from '$lib/activity/pipeline';
import { StatusTone } from '$lib/components/status';
import { formatSize } from '$lib/format';
import { audioTracks, HDR_LABELS } from '$lib/library/library';
import type { MediaFileResponse, PipelineRowResponse } from '$lib/sdk';

/** The value of a fact that needs a file. */
export const NO_FACT = '—';
export const MIXED_FACT = 'Mixed';
export const NO_FILE = 'No file';

const UHD_HEIGHT = 2160;
const UHD_LABEL = '4K';
const FACT_SEPARATOR = ' · ';

/** "4K HDR10", "1080p". */
export function qualityOf(file: MediaFileResponse): string {
	const resolution = file.quality.resolution || file.mediaInfo.height;
	const label =
		resolution === UHD_HEIGHT ? UHD_LABEL : resolution ? `${resolution}p` : file.quality.name;
	return [label, HDR_LABELS[file.mediaInfo.hdr]].filter(Boolean).join(' ');
}

/** The one value all files share, Mixed when they differ, or a dash. */
function commonFact(files: MediaFileResponse[], fact: (file: MediaFileResponse) => string): string {
	const values = [...new Set(files.map(fact).filter(Boolean))];
	if (values.length > 1) return MIXED_FACT;
	return values[0] ?? NO_FACT;
}

/** The files' quality, or the profile target while there is no file. */
export function qualityFact(files: MediaFileResponse[], profileName: string | undefined): string {
	if (files.length === 0) return profileName ? `${profileName} profile` : NO_FACT;
	return commonFact(files, qualityOf);
}

export function sizeFact(files: MediaFileResponse[]): string {
	if (files.length === 0) return NO_FACT;
	return formatSize(files.reduce((total, file) => total + file.size, 0));
}

/** The first audio track, "EN · EAC3 5.1". */
export function audioFact(files: MediaFileResponse[]): string {
	return commonFact(files, (file) => audioTracks(file)[0] ?? '');
}

interface SubtitleCount {
	found: number;
	total: number;
}

function subtitleCount(rows: (PipelineRowResponse | undefined)[]): SubtitleCount {
	const chips = rows.flatMap((row) =>
		row?.subs && row.subs.state === SubsState.SETTLED ? [row.subs] : []
	);
	const found = chips.reduce((sum, chip) => sum + chip.satisfied.length, 0);
	const missing = chips.reduce((sum, chip) => sum + chip.missing.length, 0);
	return { found, total: found + missing };
}

export interface ToneFact {
	text: string;
	/** Undefined keeps the normal text colour. */
	tone: StatusTone | undefined;
}

/** "65/66 tracks" over the wanted languages that Subtitles has settled. */
export function subtitleFact(rows: (PipelineRowResponse | undefined)[]): ToneFact {
	const { found, total } = subtitleCount(rows);
	if (total === 0) return { text: NO_FACT, tone: undefined };
	return {
		text: `${found}/${total} tracks`,
		tone: found < total ? StatusTone.WAITING : StatusTone.DONE
	};
}

/** One line for a season or episode row: "4K HDR10 · 4.2 GB · 3/3 subs", or "No file". */
export function fileFacts(
	files: MediaFileResponse[],
	rows: PipelineRowResponse | (PipelineRowResponse | undefined)[] | undefined
): string {
	if (files.length === 0) return NO_FILE;
	const parts = [commonFact(files, qualityOf), sizeFact(files)];
	const { found, total } = subtitleCount(Array.isArray(rows) ? rows : [rows]);
	if (total > 0) parts.push(`${found}/${total} subs`);
	return parts.join(FACT_SEPARATOR);
}
