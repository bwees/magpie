import type {
	StorageDiskResponse,
	StorageGroupResponse,
	StorageScope,
	StorageThresholdsResponse,
	StorageTitleResponse,
	WatchResponse
} from '$lib/sdk';
import { MediaKind } from '$lib/library/library';
import { formatSize } from '$lib/search/format';

/** Mirrors the Go `library.SuggestionReason` values. */
export enum SuggestionReason {
	NEVER_WATCHED = 'NEVER_WATCHED',
	STALE = 'STALE',
	FINISHED_SEASON = 'FINISHED_SEASON',
	LARGE = 'LARGE'
}

export const REASON_LABELS: Record<SuggestionReason, string> = {
	[SuggestionReason.NEVER_WATCHED]: 'Never watched',
	[SuggestionReason.STALE]: 'Stale',
	[SuggestionReason.FINISHED_SEASON]: 'Finished',
	[SuggestionReason.LARGE]: 'Large'
};

/** The table's groups, in order. A unit sits in the first one it qualifies for. */
export enum StorageSection {
	NEVER_WATCHED = 'NEVER_WATCHED',
	STALE = 'STALE',
	FINISHED_SEASON = 'FINISHED_SEASON',
	OTHER = 'OTHER',
	KEPT = 'KEPT'
}

export const STORAGE_SECTIONS = Object.values(StorageSection);

/** Sections that start collapsed: they aren't suggestions. */
export const COLLAPSED_SECTIONS = [StorageSection.OTHER, StorageSection.KEPT];

export const SUGGESTION_SECTIONS = [
	StorageSection.NEVER_WATCHED,
	StorageSection.STALE,
	StorageSection.FINISHED_SEASON
];

export const SECTION_LABELS: Record<StorageSection, string> = {
	[StorageSection.NEVER_WATCHED]: 'Never watched',
	[StorageSection.STALE]: 'Not watched lately',
	[StorageSection.FINISHED_SEASON]: 'Finished seasons',
	[StorageSection.OTHER]: 'Everything else',
	[StorageSection.KEPT]: 'Kept'
};

export function sectionHint(section: StorageSection, t: StorageThresholdsResponse): string {
	switch (section) {
		case StorageSection.NEVER_WATCHED:
			return `No plays, in the library ${t.neverWatchedDays}+ days`;
		case StorageSection.STALE:
			return `Last played ${t.staleDays}+ days ago`;
		case StorageSection.FINISHED_SEASON:
			return `Every episode watched, no plays in ${t.finishedSeasonDays} days`;
		case StorageSection.OTHER:
			return 'Not suggested';
		case StorageSection.KEPT:
			return 'Hidden from suggestions';
	}
}

const SECTION_REASONS: [StorageSection, SuggestionReason][] = [
	[StorageSection.NEVER_WATCHED, SuggestionReason.NEVER_WATCHED],
	[StorageSection.STALE, SuggestionReason.STALE],
	[StorageSection.FINISHED_SEASON, SuggestionReason.FINISHED_SEASON]
];

export function sectionOf(group: StorageGroupResponse): StorageSection {
	if (group.kept) return StorageSection.KEPT;
	const match = SECTION_REASONS.find(([, reason]) => group.reasons.includes(reason));
	return match ? match[0] : StorageSection.OTHER;
}

/** How the delete dialog treats the selection. */
export enum DeleteMode {
	/** Delete the files and unmonitor what they held, so nothing is grabbed again. */
	STOP_MONITORING = 'STOP_MONITORING',
	/** Remove whole titles from Magpie with their files. */
	REMOVE_TITLES = 'REMOVE_TITLES'
}

/** A movie or one season: what the page suggests, selects and deletes. */
export interface StorageUnit {
	key: string;
	title: StorageTitleResponse;
	group: StorageGroupResponse;
}

/** A title with its units in one section. */
export interface StorageRow {
	key: string;
	title: StorageTitleResponse;
	units: StorageUnit[];
	sizeBytes: number;
}

export interface StorageSectionView {
	section: StorageSection;
	rows: StorageRow[];
	units: StorageUnit[];
	sizeBytes: number;
}

export function unitKey(title: string, season: number | null): string {
	return season === null ? title : `${title}:${season}`;
}

export function isSeries(title: StorageTitleResponse): boolean {
	return title.kind === MediaKind.SERIES;
}

export function unitsOf(title: StorageTitleResponse): StorageUnit[] {
	if (!isSeries(title)) {
		return [{ key: unitKey(title.title, null), title, group: title.totals }];
	}
	return title.seasons.map((group) => ({ key: unitKey(title.title, group.season), title, group }));
}

/**
 * The units' seasons, or the whole series only when wholeSeries is set. A scope never widens to the
 * series by itself: a season without files can still be wanted.
 */
export function scopeOf(
	title: StorageTitleResponse,
	units: StorageUnit[],
	wholeSeries = false
): StorageScope {
	if (!isSeries(title)) return { titleId: title.title, seasons: [], wholeSeries: false };
	if (wholeSeries) return { titleId: title.title, seasons: [], wholeSeries: true };
	const seasons = units.flatMap((unit) => unit.group.season ?? []);
	return { titleId: title.title, seasons, wholeSeries: false };
}

export function sumBytes(units: StorageUnit[]): number {
	return units.reduce((total, unit) => total + unit.group.sizeBytes, 0);
}

const bySize = (a: { sizeBytes: number }, b: { sizeBytes: number }) => b.sizeBytes - a.sizeBytes;

/** Every non-empty section with the titles whose name matches the query, biggest first. */
export function sectionsFor(titles: StorageTitleResponse[], query: string): StorageSectionView[] {
	const needle = query.trim().toLowerCase();
	const matching = titles.filter((title) => title.name.toLowerCase().includes(needle));
	return STORAGE_SECTIONS.map((section) => {
		const rows = matching
			.map((title) => {
				const units = unitsOf(title).filter((unit) => sectionOf(unit.group) === section);
				return { key: `${section}:${title.title}`, title, units, sizeBytes: sumBytes(units) };
			})
			.filter((row) => row.units.length > 0)
			.sort(bySize);
		const units = rows.flatMap((row) => row.units);
		return { section, rows, units, sizeBytes: sumBytes(units) };
	}).filter((view) => view.units.length > 0);
}

/** What the suggestion sections can free together, for the summary at the top of the page. */
export interface SuggestionSummary {
	sections: StorageSectionView[];
	sizeBytes: number;
	units: number;
}

export function suggestionSummary(titles: StorageTitleResponse[]): SuggestionSummary {
	const sections = sectionsFor(titles, '').filter((view) =>
		SUGGESTION_SECTIONS.includes(view.section)
	);
	return {
		sections,
		sizeBytes: sections.reduce((total, view) => total + view.sizeBytes, 0),
		units: sections.reduce((total, view) => total + view.units.length, 0)
	};
}

const SECTION_REASON: Partial<Record<StorageSection, SuggestionReason>> = Object.fromEntries(
	SECTION_REASONS
);

/** The units' reasons, less the one that their section already names. */
export function alsoReasons(section: StorageSection, units: StorageUnit[]): SuggestionReason[] {
	return combinedReasons(units).filter((reason) => reason !== SECTION_REASON[section]);
}

/** The plays of several units together; viewers is the most any one unit had. */
export function combinedWatch(units: StorageUnit[]): WatchResponse {
	const watches = units.map((unit) => unit.group.watch);
	const dates = watches.flatMap((watch) => watch.lastPlayedAt ?? []).sort();
	return {
		started: watches.some((watch) => watch.started),
		lastPlayedAt: dates.at(-1) ?? null,
		plays: watches.reduce((total, watch) => total + watch.plays, 0),
		viewers: Math.max(0, ...watches.map((watch) => watch.viewers))
	};
}

export function combinedReasons(units: StorageUnit[]): SuggestionReason[] {
	const reasons = new Set(units.flatMap((unit) => unit.group.reasons as SuggestionReason[]));
	return Object.values(SuggestionReason).filter((reason) => reasons.has(reason));
}

export function seasonLabel(season: number | null): string {
	if (season === null) return '';
	return season === 0 ? 'Specials' : `Season ${season}`;
}

const MIN_RANGE = 3;

/** "S01–S03" for three or more consecutive seasons, else "S01, S03". */
export function seasonsSummary(units: StorageUnit[]): string {
	const seasons = units
		.map((unit) => unit.group.season)
		.filter((season): season is number => season !== null);
	const short = (n: number) => `S${String(n).padStart(2, '0')}`;
	const consecutive = seasons.every((n, i) => i === 0 || n === seasons[i - 1] + 1);
	if (consecutive && seasons.length >= MIN_RANGE) {
		return `${short(seasons[0])}–${short(seasons[seasons.length - 1])}`;
	}
	return seasons.map(short).join(', ');
}

const MS_PER_DAY = 86_400_000;

const RELATIVE_UNITS: { unit: Intl.RelativeTimeFormatUnit; days: number }[] = [
	{ unit: 'year', days: 365 },
	{ unit: 'month', days: 30 },
	{ unit: 'week', days: 7 },
	{ unit: 'day', days: 1 }
];

const relativeFormat = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

/** "3 months ago", "yesterday", "today". */
export function formatAge(iso: string, now: number): string {
	const days = (now - Date.parse(iso)) / MS_PER_DAY;
	const match = RELATIVE_UNITS.find((unit) => days >= unit.days);
	if (!match) return 'today';
	return relativeFormat.format(-Math.floor(days / match.days), match.unit);
}

export const NEVER_WATCHED_LABEL = 'Never';
/** Marked played in Jellyfin without a play date. */
export const WATCHED_UNDATED_LABEL = 'Watched';

export function formatLastWatched(watch: WatchResponse, now: number): string {
	if (!watch.started) return NEVER_WATCHED_LABEL;
	if (!watch.lastPlayedAt) return WATCHED_UNDATED_LABEL;
	return formatAge(watch.lastPlayedAt, now);
}

const BYTES_PER_TB = 1024 ** 4;
const TERABYTES = new Intl.NumberFormat('en', {
	maximumFractionDigits: 2,
	minimumFractionDigits: 1
});

/** Like formatSize, with TB from a terabyte up. */
export function formatStorageSize(bytes: number): string {
	if (bytes >= BYTES_PER_TB) return `${TERABYTES.format(bytes / BYTES_PER_TB)} TB`;
	return formatSize(bytes);
}

/** A disk's bar: Magpie's files, everything else and what's free, as fractions of its size. */
export interface DiskShares {
	magpie: number;
	other: number;
	otherBytes: number;
	usedBytes: number;
}

export function diskShares(disk: StorageDiskResponse): DiskShares {
	const usedBytes = Math.max(disk.totalBytes - disk.freeBytes, 0);
	const otherBytes = Math.max(usedBytes - disk.magpieBytes, 0);
	if (disk.totalBytes <= 0) return { magpie: 0, other: 0, otherBytes, usedBytes };
	return {
		magpie: disk.magpieBytes / disk.totalBytes,
		other: otherBytes / disk.totalBytes,
		otherBytes,
		usedBytes
	};
}
