import { describe, expect, it } from 'vitest';
import { SubsState } from '$lib/activity/pipeline';
import { StatusTone } from '$lib/components/status';
import { HdrFormat } from '$lib/library/library';
import { mediaFile, pipelineRow } from '$lib/testing/fixtures';
import {
	audioFact,
	fileFacts,
	NO_FACT,
	qualityFact,
	qualityOf,
	sizeFact,
	subtitleFact
} from './title-facts';

const GIGABYTE = 1024 ** 3;
const UHD = mediaFile({
	size: 4.2 * GIGABYTE,
	quality: { id: 1, name: 'WEBDL-2160p', resolution: 2160, revision: 1, source: 'WEB' },
	mediaInfo: { ...mediaFile().mediaInfo, hdr: HdrFormat.HDR10 }
});
const HD = mediaFile({ size: 2 * GIGABYTE });

describe('title facts', () => {
	it('names the quality, with HDR, or Mixed when the files differ', () => {
		expect(qualityOf(UHD)).toBe('4K HDR10');
		expect(qualityFact([UHD, UHD], '2160p')).toBe('4K HDR10');
		expect(qualityFact([UHD, HD], '2160p')).toBe('Mixed');
	});

	it('shows the profile target or a dash when there is no file yet', () => {
		expect(qualityFact([], '1080p')).toBe('1080p profile');
		expect(qualityFact([], undefined)).toBe(NO_FACT);
		expect(sizeFact([])).toBe(NO_FACT);
		expect(audioFact([])).toBe(NO_FACT);
	});

	it('adds the sizes', () => {
		expect(sizeFact([UHD, HD])).toBe('6.2 GB');
	});

	it('counts subtitle tracks over settled rows and marks missing ones as waiting', () => {
		const rows = [
			pipelineRow({ subs: { state: SubsState.SETTLED, satisfied: ['en', 'fr'], missing: ['es'] } }),
			pipelineRow({ subs: { state: SubsState.SETTLED, satisfied: ['en'], missing: [] } })
		];
		expect(subtitleFact(rows)).toEqual({ text: '3/4 tracks', tone: StatusTone.WAITING });
		expect(subtitleFact([rows[1]])).toEqual({ text: '1/1 tracks', tone: StatusTone.DONE });
		expect(subtitleFact([pipelineRow()])).toEqual({ text: NO_FACT, tone: undefined });
	});

	it('writes one line of facts for an episode row', () => {
		const row = pipelineRow({
			subs: { state: SubsState.SETTLED, satisfied: ['en', 'fr'], missing: ['es'] }
		});
		expect(fileFacts([UHD], row)).toBe('4K HDR10 · 4.2 GB · 2/3 subs');
		expect(fileFacts([], row)).toBe('No file');
	});
});
