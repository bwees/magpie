import { describe, expect, it } from 'vitest';
import type { ReleaseDecision } from '$lib/sdk';
import {
	FeatureColumn,
	Health,
	hasFeature,
	health,
	resolutionLabel,
	sourceLabel
} from './release-facts';

function release(overrides: Partial<ReleaseDecision>): ReleaseDecision {
	return {
		release: 'R1',
		name: 'Movie.2024.1080p.WEB-DL-GRP',
		indexer: 'Tracker',
		infoHash: '',
		quality: { id: 3, name: 'WEBDL-1080p', source: 'WEBDL', resolution: 1080, revision: 1 },
		formats: [],
		features: [],
		cfScore: 0,
		sizeBytes: 1,
		seeders: 0,
		publishedAt: '2024-01-01T00:00:00Z',
		freeleech: false,
		rejections: [],
		rank: 1,
		...overrides
	};
}

describe('health', () => {
	it.each([
		[200, Health.FAST],
		[50, Health.FAST],
		[49, Health.OK],
		[10, Health.OK],
		[9, Health.SLOW],
		[1, Health.SLOW],
		[0, Health.DEAD]
	])('%i seeders is %s', (seeders, want) => {
		expect(health(release({ seeders }))).toBe(want);
	});
});

describe('resolutionLabel', () => {
	it.each([
		[2160, '4K'],
		[1080, '1080p'],
		[480, '480p'],
		[0, 'Unknown']
	])('%i is %s', (resolution, want) => {
		const quality = { ...release({}).quality, resolution };
		expect(resolutionLabel(release({ quality }))).toBe(want);
	});
});

describe('sourceLabel', () => {
	it('names a remux by its quality name', () => {
		const quality = { ...release({}).quality, name: 'Remux-2160p', source: 'BLURAY' };
		expect(sourceLabel(release({ quality }))).toBe('Remux');
	});

	it.each([
		['BLURAY', 'Blu-ray'],
		['WEBDL', 'WEB-DL'],
		['WEBRIP', 'WEBRip'],
		['TV', 'TV'],
		['SOMETHING_NEW', 'SOMETHING_NEW']
	])('%s is %s', (source, want) => {
		const quality = { ...release({}).quality, source };
		expect(sourceLabel(release({ quality }))).toBe(want);
	});
});

describe('hasFeature', () => {
	it('reads parsed features and the freeleech flag', () => {
		const r = release({ features: ['DOLBY_VISION', 'ATMOS'], freeleech: true });
		expect(hasFeature(r, FeatureColumn.DOLBY_VISION)).toBe(true);
		expect(hasFeature(r, FeatureColumn.HDR)).toBe(false);
		expect(hasFeature(r, FeatureColumn.ATMOS)).toBe(true);
		expect(hasFeature(r, FeatureColumn.FREELEECH)).toBe(true);
	});

	it('treats missing features as none', () => {
		expect(hasFeature(release({ features: null }), FeatureColumn.HDR)).toBe(false);
	});
});
