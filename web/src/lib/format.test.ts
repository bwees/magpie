import { describe, expect, it } from 'vitest';
import {
	formatAge,
	formatClockTime,
	formatFullDate,
	formatRelative,
	formatSize,
	formatSpeed,
	NO_SAMPLE
} from './format';

const NOW = Date.parse('2026-10-11T12:00:00Z');
const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;
const KIB = 1024;
const MIB = KIB ** 2;
const GIB = KIB ** 3;
const TIB = KIB ** 4;

function ago(ms: number): string {
	return new Date(NOW - ms).toISOString();
}

describe('formatAge', () => {
	it.each([
		[30_000, 'now'],
		[12 * MINUTE_MS, '12 min'],
		[12 * HOUR_MS, '12 h'],
		[9 * DAY_MS, '9 d']
	])('shows an age of %i ms as %s', (age, text) => {
		expect(formatAge(ago(age), NOW)).toBe(text);
	});
});

describe('formatRelative', () => {
	it.each([
		[0, 'just now'],
		[30_000, 'just now'],
		[3 * MINUTE_MS, '3 min ago'],
		[59 * MINUTE_MS, '59 min ago'],
		[2 * HOUR_MS, '2 h ago'],
		[23 * HOUR_MS, '23 h ago'],
		[DAY_MS, 'yesterday'],
		[47 * HOUR_MS, 'yesterday'],
		[4 * DAY_MS, '4 days ago'],
		[6 * DAY_MS, '6 days ago']
	])('shows %i ms ago as "%s"', (age, text) => {
		expect(formatRelative(ago(age), NOW)).toBe(text);
	});

	it('shows a date without the year from a week ago in this year', () => {
		expect(formatRelative('2026-09-21T12:00:00Z', NOW)).toBe('Sep 21');
	});

	it('shows the year for a date in another year', () => {
		expect(formatRelative('2025-03-12T12:00:00Z', NOW)).toBe('Mar 12, 2025');
	});

	it.each([
		[30_000, 'just now'],
		[3 * MINUTE_MS, 'in 3 min'],
		[2 * HOUR_MS, 'in 2 h'],
		[DAY_MS, 'tomorrow'],
		[4 * DAY_MS, 'in 4 days']
	])('shows %i ms from now as "%s"', (wait, text) => {
		expect(formatRelative(ago(-wait), NOW)).toBe(text);
	});

	it('shows a date for a time a week or more from now', () => {
		expect(formatRelative('2026-10-30T12:00:00Z', NOW)).toBe('Oct 30');
	});
});

describe('formatFullDate', () => {
	it('gives the weekday, the date and the time for a title attribute', () => {
		expect(formatFullDate('2026-10-11T11:57:00Z', 'UTC')).toBe(
			'Sunday, October 11, 2026 at 11:57 AM'
		);
	});
});

describe('formatClockTime', () => {
	it('gives the clock time for a log row under a day header', () => {
		expect(formatClockTime('2026-10-10T23:12:00Z', 'UTC')).toBe('11:12 PM');
	});
});

describe('formatSize', () => {
	it.each([
		[0, '0 B'],
		[512, '512 B'],
		[2 * KIB, '2 KB'],
		[734_003_200, '700 MB'],
		[4_509_715_660, '4.2 GB'],
		[GIB, '1.0 GB'],
		[1_539_316_278_886, '1.4 TB'],
		[2048 * TIB, '2048.0 TB']
	])('shows %i bytes as "%s"', (bytes, text) => {
		expect(formatSize(bytes)).toBe(text);
	});
});

describe('formatSpeed', () => {
	it('shows a dash only when there is no sample', () => {
		expect(formatSpeed(undefined)).toBe(NO_SAMPLE);
		expect(formatSpeed(Number.NaN)).toBe(NO_SAMPLE);
	});

	it('shows zero as a rate, not as a dash', () => {
		expect(formatSpeed(0)).toBe('0 B/s');
	});

	it.each([
		[512, '512 B/s'],
		[2 * KIB, '2 KB/s'],
		[19_084_083, '18.2 MB/s'],
		[5 * MIB, '5.0 MB/s'],
		[1.5 * GIB, '1.5 GB/s']
	])('shows %i bytes per second as "%s"', (bps, text) => {
		expect(formatSpeed(bps)).toBe(text);
	});
});
