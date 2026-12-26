import { describe, expect, it } from 'vitest';
import type { ReleaseDecision, SearchProfileResponse } from '$lib/sdk';
import {
	HIDDEN_SEGMENT,
	ReleaseFilter,
	SIZE_BINS,
	type ReleaseSource
} from './release-filter.svelte';

const GIB = 1024 ** 3;
const WEB_2160 = { id: 18, name: 'WEBDL-2160p', source: 'WEBDL', resolution: 2160, revision: 1 };
const WEB_1080 = { id: 3, name: 'WEBDL-1080p', source: 'WEBDL', resolution: 1080, revision: 1 };

const PROFILE: SearchProfileResponse = {
	id: 'P1',
	name: 'Any',
	cutoff: 'WEBDL-2160p',
	penalizedFormats: [],
	buckets: [
		{ name: 'WEBDL-2160p', qualityIds: [WEB_2160.id], meetsCutoff: true },
		{ name: 'WEBDL-1080p', qualityIds: [WEB_1080.id], meetsCutoff: false }
	]
};

function release(
	id: string,
	quality: ReleaseDecision['quality'],
	gib: number,
	rejected = false
): ReleaseDecision {
	return {
		release: id,
		name: id,
		indexer: 'Tracker',
		infoHash: '',
		quality,
		formats: [],
		features: [],
		cfScore: 0,
		sizeBytes: gib * GIB,
		seeders: 10,
		publishedAt: '2024-01-01T00:00:00Z',
		freeleech: false,
		rejections: rejected
			? [{ reason: 'SIZE_TOO_LARGE', message: 'Too big', temporary: false }]
			: [],
		rank: 0
	};
}

const BIG_4K = release('big4k', WEB_2160, 40);
const SMALL_4K = release('small4k', WEB_2160, 10);
const HD = release('hd', WEB_1080, 4);
const TINY_REJECTED = release('tiny', WEB_1080, 1, true);

function setup(): { source: ReleaseSource; filter: ReleaseFilter } {
	const source: ReleaseSource = $state({
		releases: [HD, BIG_4K, TINY_REJECTED, SMALL_4K],
		order: ['small4k', 'big4k', 'hd'],
		profile: PROFILE
	});
	return { source, filter: new ReleaseFilter(source) };
}

const ids = (releases: ReleaseDecision[]) => releases.map((r) => r.release);

describe('ReleaseFilter', () => {
	it('shows accepted releases best first and leaves rejected ones out', () => {
		const { filter } = setup();
		expect(ids(filter.shown)).toEqual(['small4k', 'big4k', 'hd']);
		expect(filter.best).toBe('small4k');
	});

	it('groups releases by resolution, highest first, with rejected ones last', () => {
		const { filter } = setup();
		expect(filter.segments).toEqual([
			{ key: '4K', count: 2, meetsCutoff: true },
			{ key: '1080p', count: 1, meetsCutoff: false },
			{ key: HIDDEN_SEGMENT, count: 1, meetsCutoff: false }
		]);
	});

	it('narrows to one segment, and toggles back', () => {
		const { filter } = setup();
		filter.toggleSegment('1080p');
		expect(ids(filter.shown)).toEqual(['hd']);
		filter.toggleSegment('1080p');
		expect(ids(filter.shown)).toEqual(['small4k', 'big4k', 'hd']);
	});

	it('shows only rejected releases in the hidden segment', () => {
		const { filter } = setup();
		filter.toggleSegment(HIDDEN_SEGMENT);
		expect(ids(filter.shown)).toEqual(['tiny']);
	});

	it('counts the releases of the current segment in each size bin', () => {
		const { filter } = setup();
		expect(filter.bins).toHaveLength(SIZE_BINS);
		expect(filter.bins.reduce((a, b) => a + b, 0)).toBe(3);
		expect(filter.bins[0]).toBe(0);
		expect(filter.bins[SIZE_BINS - 1]).toBe(1);
	});

	it('limits the size range by bin, and keeps the low end below the high end', () => {
		const { filter } = setup();
		filter.setHighBin(SIZE_BINS / 2);
		expect(ids(filter.shown)).toEqual(['hd']);
		expect(filter.maxBytes).toBeDefined();

		filter.setLowBin(SIZE_BINS);
		expect(filter.lowBin).toBe(filter.highBin - 1);

		filter.setLowBin(0);
		filter.setHighBin(SIZE_BINS);
		expect(filter.minBytes).toBeUndefined();
		expect(filter.maxBytes).toBeUndefined();
	});

	it('keeps a size range in bytes as new releases change the scale', () => {
		const { source, filter } = setup();
		filter.setHighBin(SIZE_BINS / 2);
		const max = filter.maxBytes;
		source.releases.push(release('huge', WEB_2160, 90));
		expect(filter.maxBytes).toBe(max);
		expect(ids(filter.shown)).toEqual(['hd']);
	});

	it('keeps the high thumb above the low thumb when the scale stretches', () => {
		const { source, filter } = setup();
		filter.setLowBin(SIZE_BINS / 2);
		filter.setHighBin(SIZE_BINS / 2 + 1);
		source.releases.push(release('empty', WEB_1080, 0));
		expect(filter.highBin).toBeGreaterThan(filter.lowBin);
	});

	it('handles a single release without dividing by zero', () => {
		const source: ReleaseSource = $state({ releases: [HD], order: ['hd'], profile: PROFILE });
		const filter = new ReleaseFilter(source);
		expect(filter.bins.reduce((a, b) => a + b, 0)).toBe(1);
		expect(ids(filter.shown)).toEqual(['hd']);
	});

	it('reset clears the segment, the size range and the selection', () => {
		const { filter } = setup();
		filter.toggleSegment('4K');
		filter.setHighBin(1);
		filter.select(HD);
		filter.reset();
		expect(filter.segment).toBeUndefined();
		expect(filter.maxBytes).toBeUndefined();
		expect(filter.selected).toBeUndefined();
		expect(filter.filtered).toBe(false);
	});
});
