import { describe, expect, it } from 'vitest';
import type { HistoryEntryResponse } from '$lib/sdk';
import { EventCategory, EventType } from './event-kinds';
import { Severity } from './pipeline';
import {
	episodeScope,
	foldSteps,
	groupDays,
	groupRuns,
	HandledKind,
	handledLabel
} from './run-log';

const NOW = Date.parse('2026-10-11T12:00:00Z');
const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

let next = 0;

function entry(overrides: Partial<HistoryEntryResponse> & { ago: number }): HistoryEntryResponse {
	const { ago, ...rest } = overrides;
	next += 1;
	return {
		eventId: `E${String(next).padStart(4, '0')}`,
		at: new Date(NOW - ago).toISOString(),
		type: EventType.IMPORTED,
		severity: Severity.INFO,
		episodes: [],
		text: 'Imported',
		detail: '',
		milestone: false,
		titleId: 'S4',
		titleName: 'Station Eleven',
		topic: '',
		topicName: '',
		...rest
	};
}

describe('groupRuns', () => {
	it('folds one title run into one row with its facts', () => {
		const runs = groupRuns([
			entry({
				ago: 10 * MINUTE_MS,
				type: EventType.TRANSCODED,
				text: 'Transcoded',
				episodes: ['e1']
			}),
			entry({
				ago: 20 * MINUTE_MS,
				type: EventType.AVAILABLE,
				episodes: ['e1', 'e2'],
				text: 'Available'
			}),
			entry({ ago: 30 * MINUTE_MS, type: EventType.SUBTITLE_ADDED, episodes: ['e1'] }),
			entry({ ago: 31 * MINUTE_MS, type: EventType.SUBTITLE_MISSING, episodes: ['e2'] }),
			entry({ ago: 40 * MINUTE_MS, type: EventType.IMPORTED, episodes: ['e1', 'e2'] }),
			entry({ ago: 50 * MINUTE_MS, type: EventType.GRABBED, text: 'Grabbed from BeyondHD' })
		]);

		expect(runs).toHaveLength(1);
		expect(runs[0].subject).toBe('Station Eleven');
		expect(runs[0].headline).toBe('2 episodes available');
		expect(runs[0].category).toBe(EventCategory.AVAILABLE);
		expect(runs[0].facts).toEqual(['subs 1/2', '1 file transcoded']);
		expect(runs[0].entries).toHaveLength(6);
	});

	it('starts a new run after a gap of more than three hours', () => {
		const runs = groupRuns([entry({ ago: HOUR_MS }), entry({ ago: 5 * HOUR_MS })]);
		expect(runs).toHaveLength(2);
	});

	it('shows problems that Magpie handled as handled chips, never as Needs you', () => {
		const [run] = groupRuns([
			entry({ ago: MINUTE_MS, type: EventType.GRABBED, text: 'Grabbed from BeyondHD' }),
			entry({ ago: 2 * MINUTE_MS, type: EventType.DOWNLOAD_FAILED, severity: Severity.WARN }),
			entry({ ago: 3 * MINUTE_MS, type: EventType.JOB_FAILED, severity: Severity.WARN })
		]);
		expect(run.handled).toEqual([
			{ kind: HandledKind.STALLED, count: 1 },
			{ kind: HandledKind.RETRIED, count: 1 }
		]);
		expect(run.needsYou).toBe(false);
		expect(run.handled.map(handledLabel)).toEqual([
			'1 stalled download re-grabbed',
			'1 transcode retry'
		]);
	});

	it('marks a run that left a problem in Needs you', () => {
		const [run] = groupRuns([
			entry({
				ago: MINUTE_MS,
				type: EventType.IMPORT_FAILED,
				severity: Severity.ERROR,
				text: 'Import failed'
			})
		]);
		expect(run.needsYou).toBe(true);
		expect(run.headline).toBe('Import stopped');
	});

	it('takes a problem out of Needs you when a later step of that episode fixes it', () => {
		const importFailed = (ago: number, episodes: string[]) =>
			entry({ ago, type: EventType.IMPORT_FAILED, severity: Severity.ERROR, episodes });
		const available = (ago: number, episodes: string[]) =>
			entry({ ago, type: EventType.AVAILABLE, episodes, text: 'Available' });

		const [fixed] = groupRuns([available(MINUTE_MS, ['e1']), importFailed(HOUR_MS, ['e1'])]);
		expect(fixed.needsYou).toBe(false);

		const [open] = groupRuns([available(MINUTE_MS, ['e2']), importFailed(HOUR_MS, ['e1'])]);
		expect(open.needsYou).toBe(true);
	});

	it('merges a service failure and its recovery into one row', () => {
		const service = {
			titleId: null,
			titleName: '',
			topic: 'SERVICE:QBITTORRENT',
			topicName: 'qBittorrent'
		};
		const runs = groupRuns([
			entry({ ago: HOUR_MS, type: EventType.SERVICE_HEALTH, text: 'Reachable again', ...service }),
			entry({
				ago: HOUR_MS + 4 * MINUTE_MS,
				type: EventType.SERVICE_HEALTH,
				text: 'Unreachable',
				severity: Severity.ERROR,
				...service
			})
		]);
		expect(runs).toHaveLength(1);
		expect(runs[0].subject).toBe('qBittorrent');
		expect(runs[0].headline).toBe('Down for 4 min');
		expect(runs[0].needsYou).toBe(false);
	});

	it('keeps each request on its own row and hides download removals', () => {
		const runs = groupRuns([
			entry({
				ago: MINUTE_MS,
				type: EventType.REQUEST_CREATED,
				text: 'Maya Lin requested a movie'
			}),
			entry({
				ago: 2 * MINUTE_MS,
				type: EventType.REQUEST_CREATED,
				text: 'Ana requested a series'
			}),
			entry({ ago: 3 * MINUTE_MS, type: EventType.DOWNLOAD_REMOVED })
		]);
		expect(runs.map((run) => run.headline)).toEqual([
			'Maya Lin requested a movie',
			'Ana requested a series'
		]);
	});
});

describe('groupDays', () => {
	it('puts runs under Today, Yesterday and a date', () => {
		const runs = groupRuns([
			entry({ ago: HOUR_MS }),
			entry({ ago: DAY_MS + HOUR_MS }),
			entry({ ago: 3 * DAY_MS })
		]);
		expect(groupDays(runs, NOW, 'UTC').map((day) => day.label)).toEqual([
			'Today',
			'Yesterday',
			'Thursday, Oct 8'
		]);
	});
});

describe('episodeScope', () => {
	const codes: Record<string, { season: number; number: number }> = {
		a: { season: 2, number: 1 },
		b: { season: 2, number: 2 },
		c: { season: 2, number: 3 },
		d: { season: 2, number: 7 }
	};
	const codeOf = (id: string) => codes[id];

	it('names one episode, a range, or a count', () => {
		expect(episodeScope([])).toBe('');
		expect(episodeScope(['a'], codeOf)).toBe('S02E01');
		expect(episodeScope(['c', 'a', 'b'], codeOf)).toBe('S02E01–E03');
		expect(episodeScope(['a', 'd'], codeOf)).toBe('2 episodes');
		expect(episodeScope(['x', 'y', 'z'])).toBe('3 episodes');
	});
});

describe('foldSteps', () => {
	it('folds repeated steps into one line with a count, oldest first', () => {
		const lines = foldSteps([
			entry({ ago: MINUTE_MS, type: EventType.IMPORTED, text: 'Imported', episodes: ['e2'] }),
			entry({ ago: 2 * MINUTE_MS, type: EventType.IMPORTED, text: 'Imported', episodes: ['e1'] }),
			entry({ ago: 3 * MINUTE_MS, type: EventType.GRABBED, text: 'Grabbed from BeyondHD' })
		]);
		expect(lines.map((line) => [line.text, line.count, line.episodes])).toEqual([
			['Grabbed from BeyondHD', 1, []],
			['Imported', 2, ['e1', 'e2']]
		]);
	});
});
