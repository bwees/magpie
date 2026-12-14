import type { TimelineEntryResponse } from '$lib/sdk';
import { plural } from '$lib/format';
import {
	EventCategory,
	EventType,
	HIDDEN_TYPES,
	STANDALONE_CATEGORIES,
	categoryOf
} from './event-kinds';
import { Severity } from './pipeline';

/** Steps less than this far apart belong to one run. */
export const RUN_GAP_MS = 3 * 60 * 60_000;
const MINUTE_MS = 60_000;
const LOCALE = 'en-US';
const TODAY = 'Today';
const YESTERDAY = 'Yesterday';

/** A history or timeline entry. History entries also name their title or topic. */
export interface LogEntry extends TimelineEntryResponse {
	titleId?: string | null;
	titleName?: string;
	topic?: string;
	topicName?: string;
}

/** A problem that Magpie handled on its own during a run. It shows amber, never red. */
export enum HandledKind {
	STALLED = 'STALLED',
	RETRIED = 'RETRIED'
}

export interface Handled {
	kind: HandledKind;
	count: number;
}

const HANDLED_LABELS: Record<HandledKind, (count: number) => string> = {
	[HandledKind.STALLED]: (count) =>
		`${plural(count, 'stalled download', 'stalled downloads')} re-grabbed`,
	[HandledKind.RETRIED]: (count) => plural(count, 'transcode retry', 'transcode retries')
};

/** "1 stalled download re-grabbed", "2 transcode retries". */
export function handledLabel(handled: Handled): string {
	return HANDLED_LABELS[handled.kind](handled.count);
}

/** One pass of a title, an agent or a service: what Magpie did for it in one sitting. */
export interface Run<T extends LogEntry = LogEntry> {
	key: string;
	titleId: string | null;
	subject: string;
	/** Newest first. */
	entries: T[];
	newest: string;
	headline: string;
	category: EventCategory;
	facts: string[];
	handled: Handled[];
	/** The run left a problem that is in "Needs you". */
	needsYou: boolean;
	steps: number;
	episodes: string[];
}

export interface LogDay<T extends LogEntry = LogEntry> {
	key: string;
	label: string;
	/** Rows of today show "3 h ago". Rows of past days show the clock time. */
	today: boolean;
	runs: Run<T>[];
}

/** Repeated steps of a run in one line, such as "Imported ×9". */
export interface StepLine {
	key: string;
	type: string;
	category: EventCategory;
	text: string;
	detail: string;
	severity: string;
	milestone: boolean;
	count: number;
	/** Oldest first. */
	episodes: string[];
	/** The newest step of the line. */
	at: string;
}

/** A season and episode number, for "S02E01–E03". */
export interface EpisodeCode {
	season: number;
	number: number;
}

const CODE_WIDTH = 2;
const pad = (n: number) => String(n).padStart(CODE_WIDTH, '0');

/**
 * "S02E05" for one episode, "S02E01–E03" for a run in one season, else "4 episodes". codeOf finds an
 * episode's numbers. Without them the count shows.
 */
export function episodeScope(
	ids: string[],
	codeOf: (id: string) => EpisodeCode | undefined = () => undefined
): string {
	if (ids.length === 0) return '';
	const codes = ids.map(codeOf);
	const known = codes.filter((code): code is EpisodeCode => code !== undefined);
	if (known.length === ids.length) {
		const sorted = [...known].sort((a, b) => a.season - b.season || a.number - b.number);
		const first = sorted[0];
		const last = sorted[sorted.length - 1];
		const head = `S${pad(first.season)}E${pad(first.number)}`;
		if (sorted.length === 1) return head;
		const contiguous = sorted.every(
			(code, i) =>
				i === 0 || (code.season === first.season && code.number === sorted[i - 1].number + 1)
		);
		if (contiguous) return `${head}–E${pad(last.number)}`;
	}
	return plural(ids.length, 'episode', 'episodes');
}

function count<T extends LogEntry>(entries: T[], type: EventType, severity?: Severity): number {
	return entries.filter((e) => e.type === type && (!severity || e.severity === severity)).length;
}

function uniqueEpisodes<T extends LogEntry>(entries: T[]): string[] {
	return [...new Set([...entries].reverse().flatMap((e) => e.episodes))];
}

/** The scope of an entry that names no episode. */
const WHOLE_TITLE = '';

/** True when the newest entry for an episode, or for the whole title, is an error. */
function leftProblem(entries: LogEntry[]): boolean {
	const settled = new Set<string>();
	for (const entry of entries) {
		const scopes = entry.episodes.length > 0 ? entry.episodes : [WHOLE_TITLE];
		const open = scopes.filter((scope) => !settled.has(scope));
		if (open.length > 0 && entry.severity === Severity.ERROR) return true;
		open.forEach((scope) => settled.add(scope));
	}
	return false;
}

function runKey(entry: LogEntry): string {
	if (STANDALONE_CATEGORIES.includes(categoryOf(entry.type))) return `event:${entry.eventId}`;
	if (entry.titleId) return `title:${entry.titleId}`;
	if (entry.topic) return `topic:${entry.topic}`;
	return `event:${entry.eventId}`;
}

function minutesBetween(entries: LogEntry[]): number {
	const times = entries.map((e) => Date.parse(e.at));
	return Math.round((Math.max(...times) - Math.min(...times)) / MINUTE_MS);
}

function summarize<T extends LogEntry>(key: string, entries: T[]): Run<T> {
	const newest = entries[0];
	const has = (type: EventType) => entries.some((e) => e.type === type);
	const available = uniqueEpisodes(entries.filter((e) => e.type === EventType.AVAILABLE));
	const grab = entries.find((e) => e.type === EventType.GRABBED);
	const failed = entries.some((e) => e.severity === Severity.ERROR);
	const recovered = !newest.titleId && failed && newest.severity === Severity.INFO;

	let headline = newest.text;
	let category = categoryOf(newest.type);
	if (recovered) {
		headline = `Down for ${minutesBetween(entries)} min`;
	} else if (available.length > 1) {
		headline = `${available.length} episodes available`;
		category = EventCategory.AVAILABLE;
	} else if (has(EventType.AVAILABLE)) {
		headline = 'Available';
		category = EventCategory.AVAILABLE;
	} else if (has(EventType.IMPORT_FAILED)) {
		headline = 'Import stopped';
		category = EventCategory.IMPORT;
	} else if (grab) {
		headline = grab.text;
		category = EventCategory.DOWNLOAD;
	}

	const facts: string[] = [];
	const subsAdded = count(entries, EventType.SUBTITLE_ADDED);
	const subsMissing = count(entries, EventType.SUBTITLE_MISSING);
	if (subsAdded + subsMissing > 0) facts.push(`subs ${subsAdded}/${subsAdded + subsMissing}`);
	const transcoded = count(entries, EventType.TRANSCODED);
	if (transcoded > 0) facts.push(`${plural(transcoded, 'file', 'files')} transcoded`);

	const handled: Handled[] = [
		{ kind: HandledKind.STALLED, count: count(entries, EventType.DOWNLOAD_FAILED) },
		{ kind: HandledKind.RETRIED, count: count(entries, EventType.JOB_FAILED, Severity.WARN) }
	].filter((item) => item.count > 0);

	return {
		key: `${key}:${newest.eventId}`,
		titleId: newest.titleId ?? null,
		subject: newest.titleName || newest.topicName || '',
		entries,
		newest: newest.at,
		headline,
		category,
		facts,
		handled,
		needsYou: leftProblem(entries),
		steps: entries.length,
		episodes: uniqueEpisodes(entries)
	};
}

/** Groups a newest-first log into runs: the same title or topic, with no gap over RUN_GAP_MS. */
export function groupRuns<T extends LogEntry>(entries: T[], gapMs = RUN_GAP_MS): Run<T>[] {
	const open = new Map<string, T[]>();
	const runs: [string, T[]][] = [];
	for (const entry of entries) {
		if (HIDDEN_TYPES.includes(entry.type)) continue;
		const key = runKey(entry);
		const run = open.get(key);
		if (run && Date.parse(run[run.length - 1].at) - Date.parse(entry.at) <= gapMs) {
			run.push(entry);
			continue;
		}
		const fresh = [entry];
		open.set(key, fresh);
		runs.push([key, fresh]);
	}
	return runs.map(([key, list]) => summarize(key, list));
}

function dayKey(at: string | number, timeZone?: string): string {
	return new Intl.DateTimeFormat('en-CA', { timeZone }).format(new Date(at));
}

/** Runs under day headers: Today, Yesterday, then "Thursday, Oct 8". */
export function groupDays<T extends LogEntry>(
	runs: Run<T>[],
	now = Date.now(),
	timeZone?: string
): LogDay<T>[] {
	const today = dayKey(now, timeZone);
	const yesterday = dayKey(now - 24 * 60 * MINUTE_MS, timeZone);
	const named = new Intl.DateTimeFormat(LOCALE, {
		weekday: 'long',
		month: 'short',
		day: 'numeric',
		timeZone
	});
	const days = new Map<string, LogDay<T>>();
	for (const run of runs) {
		const key = dayKey(run.newest, timeZone);
		const label =
			key === today ? TODAY : key === yesterday ? YESTERDAY : named.format(new Date(run.newest));
		const day = days.get(key) ?? { key, label, today: key === today, runs: [] };
		day.runs.push(run);
		days.set(key, day);
	}
	return [...days.values()];
}

/** The steps of a run, oldest first, with repeated steps folded into one line. */
export function foldSteps<T extends LogEntry>(entries: T[]): StepLine[] {
	const lines = new Map<string, StepLine>();
	for (const entry of [...entries].reverse()) {
		const key = `${entry.type}:${entry.text}`;
		const line = lines.get(key);
		if (line) {
			line.count += 1;
			line.episodes = [...new Set([...line.episodes, ...entry.episodes])];
			line.at = entry.at;
			continue;
		}
		lines.set(key, {
			key: `${key}:${entry.eventId}`,
			type: entry.type,
			category: categoryOf(entry.type),
			text: entry.text,
			detail: entry.detail,
			severity: entry.severity,
			milestone: entry.milestone,
			count: 1,
			episodes: [...entry.episodes],
			at: entry.at
		});
	}
	return [...lines.values()];
}
