/** The one format for times, sizes and speeds on every page. */

const LOCALE = 'en-US';

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;
const WEEK_MS = 7 * DAY_MS;

const JUST_NOW = 'just now';
const YESTERDAY = 'yesterday';
const TOMORROW = 'tomorrow';

const THIS_YEAR = new Intl.DateTimeFormat(LOCALE, { month: 'short', day: 'numeric' });
const OTHER_YEAR = new Intl.DateTimeFormat(LOCALE, {
	month: 'short',
	day: 'numeric',
	year: 'numeric'
});

/**
 * "3 min ago", "2 h ago", "yesterday", "4 days ago", then "Sep 21", and "Mar 12, 2025" in other years.
 * A future time reads "in 3 min", "in 2 h", "tomorrow", "in 4 days".
 */
export function formatRelative(at: string, now = Date.now()): string {
	const then = new Date(at);
	const past = now >= then.getTime();
	const span = Math.abs(now - then.getTime());
	const relative = (amount: string) => (past ? `${amount} ago` : `in ${amount}`);
	if (span < MINUTE_MS) return JUST_NOW;
	if (span < HOUR_MS) return relative(`${Math.floor(span / MINUTE_MS)} min`);
	if (span < DAY_MS) return relative(`${Math.floor(span / HOUR_MS)} h`);
	if (span < 2 * DAY_MS) return past ? YESTERDAY : TOMORROW;
	if (span < WEEK_MS) return relative(`${Math.floor(span / DAY_MS)} days`);
	const sameYear = then.getFullYear() === new Date(now).getFullYear();
	return (sameYear ? THIS_YEAR : OTHER_YEAR).format(then);
}

/** The start of the local day of now, as an ISO time: "since" for what happened today. */
export function startOfDay(now = Date.now()): string {
	const day = new Date(now);
	day.setHours(0, 0, 0, 0);
	return day.toISOString();
}

const AGE_NOW = 'now';

/** "now", "12 min", "12 h", "9 d": how long a problem has been open, for a narrow row. */
export function formatAge(at: string, now = Date.now()): string {
	const age = now - new Date(at).getTime();
	if (age < MINUTE_MS) return AGE_NOW;
	if (age < HOUR_MS) return `${Math.floor(age / MINUTE_MS)} min`;
	if (age < DAY_MS) return `${Math.floor(age / HOUR_MS)} h`;
	return `${Math.floor(age / DAY_MS)} d`;
}

/** "Sunday, October 11, 2026 at 11:57 AM", for the title attribute of a relative time. */
export function formatFullDate(at: string, timeZone?: string): string {
	return new Intl.DateTimeFormat(LOCALE, {
		dateStyle: 'full',
		timeStyle: 'short',
		timeZone
	}).format(new Date(at));
}

/** "11:12 PM", for a log row under a day header. */
export function formatClockTime(at: string, timeZone?: string): string {
	return new Intl.DateTimeFormat(LOCALE, { timeStyle: 'short', timeZone }).format(new Date(at));
}

const BYTE_STEP = 1024;
const SIZE_UNITS = ['B', 'KB', 'MB', 'GB', 'TB'];
const SPEED_UNITS = ['B/s', 'KB/s', 'MB/s', 'GB/s'];
const FIRST_DECIMAL_SIZE_UNIT = SIZE_UNITS.indexOf('GB');
const FIRST_DECIMAL_SPEED_UNIT = SPEED_UNITS.indexOf('MB/s');

const ONE_DECIMAL = new Intl.NumberFormat(LOCALE, {
	minimumFractionDigits: 1,
	maximumFractionDigits: 1,
	useGrouping: false
});
const NO_DECIMAL = new Intl.NumberFormat(LOCALE, {
	maximumFractionDigits: 0,
	useGrouping: false
});

/** The speed text when no sample has come in yet. */
export const NO_SAMPLE = '—';

function scaled(amount: number, units: string[], firstDecimalUnit: number): string {
	let value = amount;
	let unit = 0;
	while (value >= BYTE_STEP && unit < units.length - 1) {
		value /= BYTE_STEP;
		unit += 1;
	}
	const number = unit >= firstDecimalUnit ? ONE_DECIMAL : NO_DECIMAL;
	return `${number.format(value)} ${units[unit]}`;
}

/** "700 MB", "4.2 GB", "1.4 TB". GB and TB show one decimal. */
export function formatSize(bytes: number): string {
	return scaled(bytes, SIZE_UNITS, FIRST_DECIMAL_SIZE_UNIT);
}

/** "18.2 MB/s"; "0 B/s" for a sample of zero; a dash only when there is no sample. */
export function formatSpeed(bytesPerSecond: number | undefined): string {
	if (bytesPerSecond === undefined || Number.isNaN(bytesPerSecond)) return NO_SAMPLE;
	return scaled(Math.max(bytesPerSecond, 0), SPEED_UNITS, FIRST_DECIMAL_SPEED_UNIT);
}

/** "1 agent", "2 agents". */
export function plural(count: number, one: string, many: string): string {
	return `${count} ${count === 1 ? one : many}`;
}
