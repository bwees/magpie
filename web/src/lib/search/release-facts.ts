import type { ReleaseDecision } from '$lib/sdk';

export enum Health {
	FAST = 'Fast',
	OK = 'OK',
	SLOW = 'Slow',
	DEAD = 'Dead'
}

const FAST_SEEDERS = 50;
const OK_SEEDERS = 10;

/** How quickly a release is likely to download, from its seeders. */
export function health(release: ReleaseDecision): Health {
	if (release.seeders >= FAST_SEEDERS) return Health.FAST;
	if (release.seeders >= OK_SEEDERS) return Health.OK;
	if (release.seeders > 0) return Health.SLOW;
	return Health.DEAD;
}

export const HEALTH_TEXT_CLASS: Record<Health, string> = {
	[Health.FAST]: 'text-emerald-600 dark:text-emerald-400',
	[Health.OK]: 'text-amber-600 dark:text-amber-400',
	[Health.SLOW]: 'text-orange-600 dark:text-orange-400',
	[Health.DEAD]: 'text-destructive'
};

const UHD_RESOLUTION = 2160;
const UNKNOWN_RESOLUTION = 'Unknown';

export function resolutionLabel(release: ReleaseDecision): string {
	const { resolution } = release.quality;
	if (resolution >= UHD_RESOLUTION) return '4K';
	if (resolution > 0) return `${resolution}p`;
	return UNKNOWN_RESOLUTION;
}

/** Labels for the Go `QualitySource` values; other sources show as they are. */
const SOURCE_LABEL: Record<string, string> = {
	BLURAY: 'Blu-ray',
	WEBDL: 'WEB-DL',
	WEBRIP: 'WEBRip',
	CAM: 'Cam',
	TELESYNC: 'Telesync',
	TELECINE: 'Telecine',
	WORKPRINT: 'Workprint'
};

const REMUX_PREFIX = 'Remux';

export function sourceLabel(release: ReleaseDecision): string {
	if (release.quality.name.startsWith(REMUX_PREFIX)) return REMUX_PREFIX;
	return SOURCE_LABEL[release.quality.source] ?? release.quality.source;
}

/** The yes-or-no columns of the release table: the Go `ReleaseFeature` values, plus freeleech. */
export enum FeatureColumn {
	DOLBY_VISION = 'DOLBY_VISION',
	HDR = 'HDR',
	ATMOS = 'ATMOS',
	LOSSLESS_AUDIO = 'LOSSLESS_AUDIO',
	FREELEECH = 'FREELEECH'
}

export const FEATURE_COLUMNS: { column: FeatureColumn; label: string; title: string }[] = [
	{ column: FeatureColumn.DOLBY_VISION, label: 'DV', title: 'Dolby Vision' },
	{ column: FeatureColumn.HDR, label: 'HDR', title: 'HDR' },
	{ column: FeatureColumn.ATMOS, label: 'Atmos', title: 'Dolby Atmos' },
	{ column: FeatureColumn.LOSSLESS_AUDIO, label: 'Lossless', title: 'Lossless audio' },
	{ column: FeatureColumn.FREELEECH, label: 'Free', title: 'Freeleech' }
];

export function hasFeature(release: ReleaseDecision, column: FeatureColumn): boolean {
	if (column === FeatureColumn.FREELEECH) return release.freeleech;
	return (release.features ?? []).includes(column);
}

export function rejectionText(release: ReleaseDecision): string {
	return (release.rejections ?? []).map((r) => r.message).join('. ');
}
